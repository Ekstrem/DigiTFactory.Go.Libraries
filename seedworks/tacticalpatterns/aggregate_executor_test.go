package tacticalpatterns

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/definition"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/repository"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

type executorTestModel struct {
	id            uuid.UUID
	version       int64
	correlationID uuid.UUID
	commandName   string
	subjectName   string
	valueObjects  map[string]any
}

func (m executorTestModel) ID() uuid.UUID               { return m.id }
func (m executorTestModel) Version() int64              { return m.version }
func (m executorTestModel) CorrelationToken() uuid.UUID { return m.correlationID }
func (m executorTestModel) CommandName() string         { return m.commandName }
func (m executorTestModel) SubjectName() string         { return m.subjectName }
func (m executorTestModel) Invariants() map[string]any  { return m.valueObjects }
func (m executorTestModel) GetValueObjects() map[string]any {
	return m.valueObjects
}

type executorFakeRepository[T AnemicModel] struct {
	getByID func(context.Context, uuid.UUID) ([]T, error)
}

func (r *executorFakeRepository[T]) GetByID(ctx context.Context, id uuid.UUID) ([]T, error) {
	if r.getByID == nil {
		return nil, nil
	}
	return r.getByID(ctx, id)
}

func (r *executorFakeRepository[T]) GetByIDAndVersion(context.Context, uuid.UUID, int64) (T, error) {
	var zero T
	return zero, nil
}

func (r *executorFakeRepository[T]) GetByCorrelationToken(context.Context, uuid.UUID) (T, error) {
	var zero T
	return zero, nil
}

func TestNewAggregateExecutorRejectsNilDependencies(t *testing.T) {
	validRepository := &executorFakeRepository[*executorTestModel]{}
	validFactory := func(id uuid.UUID) *executorTestModel { return &executorTestModel{id: id} }
	validPublish := func(context.Context, *events.DomainEvent) error { return nil }
	var typedNilRepository *executorFakeRepository[*executorTestModel]

	tests := []struct {
		name       string
		repository repository.AnemicModelRepository[*executorTestModel]
		factory    EmptyModelFactory[*executorTestModel]
		publish    PublishFunc
		wantError  error
	}{
		{
			name:       "nil repository",
			repository: nil,
			factory:    validFactory,
			publish:    validPublish,
			wantError:  ErrNilAggregateRepository,
		},
		{
			name:       "typed nil repository",
			repository: typedNilRepository,
			factory:    validFactory,
			publish:    validPublish,
			wantError:  ErrNilAggregateRepository,
		},
		{
			name:       "nil empty model factory",
			repository: validRepository,
			factory:    nil,
			publish:    validPublish,
			wantError:  ErrNilEmptyModelFactory,
		},
		{
			name:       "nil publish function",
			repository: validRepository,
			factory:    validFactory,
			publish:    nil,
			wantError:  ErrNilPublishFunc,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			executor, err := NewAggregateExecutor(test.repository, test.factory, test.publish)
			if executor != nil {
				t.Fatalf("NewAggregateExecutor() executor = %#v, want nil", executor)
			}
			if !errors.Is(err, test.wantError) {
				t.Fatalf("NewAggregateExecutor() error = %v, want %v", err, test.wantError)
			}
		})
	}
}

func TestAggregateExecutorSelectsLatestModelByVersion(t *testing.T) {
	id := uuid.New()
	models := []*executorTestModel{
		{id: id, version: 7},
		{id: id, version: 19},
		{id: id, version: 11},
	}
	repository := &executorFakeRepository[*executorTestModel]{
		getByID: func(_ context.Context, gotID uuid.UUID) ([]*executorTestModel, error) {
			if gotID != id {
				t.Fatalf("GetByID() id = %v, want %v", gotID, id)
			}
			return models, nil
		},
	}
	executor := newAggregateExecutorForTest(t, repository, nil)
	domainResult := &result.AggregateResult{ResultStatus: result.Exception}

	gotResult, err := executor.Execute(context.Background(), id, func(model *executorTestModel) *result.AggregateResult {
		if model != models[1] {
			t.Fatalf("operation model = %#v, want latest model %#v", model, models[1])
		}
		return domainResult
	})
	if err != nil {
		t.Fatalf("Execute() error = %v, want nil", err)
	}
	if gotResult != domainResult {
		t.Fatalf("Execute() result = %#v, want original domain result %#v", gotResult, domainResult)
	}
}

func TestAggregateExecutorUsesEmptyFactoryForEmptyStream(t *testing.T) {
	id := uuid.New()
	repository := &executorFakeRepository[*executorTestModel]{}
	factoryCalls := 0
	empty := &executorTestModel{id: id}
	executor, err := NewAggregateExecutor(
		repository,
		func(gotID uuid.UUID) *executorTestModel {
			factoryCalls++
			if gotID != id {
				t.Fatalf("EmptyModelFactory() id = %v, want %v", gotID, id)
			}
			return empty
		},
		func(context.Context, *events.DomainEvent) error {
			t.Fatal("PublishFunc() called for Exception result")
			return nil
		},
	)
	if err != nil {
		t.Fatalf("NewAggregateExecutor() error = %v, want nil", err)
	}

	gotResult, err := executor.Execute(context.Background(), id, func(model *executorTestModel) *result.AggregateResult {
		if model != empty {
			t.Fatalf("operation model = %#v, want empty model %#v", model, empty)
		}
		return &result.AggregateResult{ResultStatus: result.Exception}
	})
	if err != nil {
		t.Fatalf("Execute() error = %v, want nil", err)
	}
	if gotResult == nil || gotResult.ResultStatus != result.Exception {
		t.Fatalf("Execute() result = %#v, want Exception", gotResult)
	}
	if factoryCalls != 1 {
		t.Fatalf("EmptyModelFactory() calls = %d, want 1", factoryCalls)
	}
}

func TestAggregateExecutorWrapsRepositoryError(t *testing.T) {
	repositoryError := errors.New("repository unavailable")
	repository := &executorFakeRepository[*executorTestModel]{
		getByID: func(context.Context, uuid.UUID) ([]*executorTestModel, error) {
			return nil, repositoryError
		},
	}
	executor := newAggregateExecutorForTest(t, repository, nil)
	operationCalled := false

	gotResult, err := executor.Execute(context.Background(), uuid.New(), func(*executorTestModel) *result.AggregateResult {
		operationCalled = true
		return &result.AggregateResult{ResultStatus: result.Exception}
	})
	if gotResult != nil {
		t.Fatalf("Execute() result = %#v, want nil", gotResult)
	}
	if !errors.Is(err, repositoryError) {
		t.Fatalf("Execute() error = %v, want wrapped repository error", err)
	}
	if err == repositoryError {
		t.Fatal("Execute() returned repository error without execution context")
	}
	if operationCalled {
		t.Fatal("operation called after repository error")
	}
}

func TestAggregateExecutorRejectsNilOperation(t *testing.T) {
	executor := newAggregateExecutorForTest(t, &executorFakeRepository[*executorTestModel]{}, nil)
	gotResult, err := executor.Execute(context.Background(), uuid.New(), nil)
	if gotResult != nil {
		t.Fatalf("Execute() result = %#v, want nil", gotResult)
	}
	if !errors.Is(err, ErrNilAggregateOperation) {
		t.Fatalf("Execute() error = %v, want ErrNilAggregateOperation", err)
	}
}

func TestAggregateExecutorRejectsNilOperationResult(t *testing.T) {
	executor := newAggregateExecutorForTest(t, &executorFakeRepository[*executorTestModel]{}, nil)
	gotResult, err := executor.Execute(context.Background(), uuid.New(), func(*executorTestModel) *result.AggregateResult {
		return nil
	})
	if gotResult != nil {
		t.Fatalf("Execute() result = %#v, want nil", gotResult)
	}
	if !errors.Is(err, ErrNilAggregateResult) {
		t.Fatalf("Execute() error = %v, want ErrNilAggregateResult", err)
	}
}

func TestAggregateExecutorRejectsTypedNilOperationModels(t *testing.T) {
	validModel := &executorTestModel{id: uuid.New(), version: 1}
	var typedNilModel *executorTestModel
	tests := map[string]*result.AggregateResult{
		"typed nil aggregate": newExecutorTestResult(typedNilModel, validModel, result.Success),
		"typed nil model":     newExecutorTestResult(validModel, typedNilModel, result.Success),
	}

	for name, operationResult := range tests {
		t.Run(name, func(t *testing.T) {
			publishCalls := 0
			executor := newAggregateExecutorForTest(
				t,
				&executorFakeRepository[*executorTestModel]{},
				func(context.Context, *events.DomainEvent) error {
					publishCalls++
					return nil
				},
			)
			gotResult, err := executor.Execute(context.Background(), uuid.New(), func(*executorTestModel) *result.AggregateResult {
				return operationResult
			})
			if gotResult != nil {
				t.Fatalf("Execute() result = %#v, want nil", gotResult)
			}
			if !errors.Is(err, events.ErrInvalidAggregateResult) {
				t.Fatalf("Execute() error = %v, want events.ErrInvalidAggregateResult", err)
			}
			if publishCalls != 0 {
				t.Fatalf("PublishFunc() calls = %d, want 0", publishCalls)
			}
		})
	}
}

func TestAggregateExecutorExceptionReturnsWithoutPublish(t *testing.T) {
	publishCalls := 0
	executor := newAggregateExecutorForTest(
		t,
		&executorFakeRepository[*executorTestModel]{},
		func(context.Context, *events.DomainEvent) error {
			publishCalls++
			return nil
		},
	)
	domainResult := &result.AggregateResult{
		ResultStatus: result.Exception,
		Reasons:      []string{"invariant violated"},
	}

	gotResult, err := executor.Execute(context.Background(), uuid.New(), func(*executorTestModel) *result.AggregateResult {
		return domainResult
	})
	if err != nil {
		t.Fatalf("Execute() error = %v, want nil", err)
	}
	if gotResult != domainResult {
		t.Fatalf("Execute() result = %#v, want original domain result %#v", gotResult, domainResult)
	}
	if publishCalls != 0 {
		t.Fatalf("PublishFunc() calls = %d, want 0", publishCalls)
	}
}

func TestAggregateExecutorPublishesSuccessAndWarningsExactlyOnce(t *testing.T) {
	for _, status := range []result.DomainOperationResult{result.Success, result.WithWarnings} {
		t.Run(status.String(), func(t *testing.T) {
			id := uuid.New()
			actedOn := &executorTestModel{id: id, version: 41}
			resulting := &executorTestModel{
				id:            id,
				version:       42,
				correlationID: uuid.New(),
				commandName:   "RenameOrder",
				subjectName:   "Order",
			}
			domainResult := newExecutorTestResult(actedOn, resulting, status)
			var published []*events.DomainEvent
			executor := newAggregateExecutorForTest(
				t,
				&executorFakeRepository[*executorTestModel]{},
				func(_ context.Context, event *events.DomainEvent) error {
					published = append(published, event)
					return nil
				},
			)

			gotResult, err := executor.Execute(context.Background(), id, func(*executorTestModel) *result.AggregateResult {
				return domainResult
			})
			if err != nil {
				t.Fatalf("Execute() error = %v, want nil", err)
			}
			if gotResult != domainResult {
				t.Fatalf("Execute() result = %#v, want original domain result %#v", gotResult, domainResult)
			}
			if len(published) != 1 {
				t.Fatalf("PublishFunc() calls = %d, want 1", len(published))
			}
			event := published[0]
			if event.ID() != id {
				t.Errorf("event ID = %v, want %v", event.ID(), id)
			}
			if event.Version() != actedOn.Version() {
				t.Errorf("event acted-on version = %d, want %d", event.Version(), actedOn.Version())
			}
			if event.Command == nil {
				t.Fatal("event Command = nil")
			}
			if event.Command.Version() != resulting.Version() {
				t.Errorf("event resulting version = %d, want %d", event.Command.Version(), resulting.Version())
			}
			if event.ResultStatus != status {
				t.Errorf("event status = %v, want %v", event.ResultStatus, status)
			}
		})
	}
}

func TestAggregateExecutorWrapsPublisherError(t *testing.T) {
	publisherError := errors.New("publisher unavailable")
	id := uuid.New()
	actedOn := &executorTestModel{id: id, version: 3}
	resulting := &executorTestModel{id: id, version: 4}
	executor := newAggregateExecutorForTest(
		t,
		&executorFakeRepository[*executorTestModel]{},
		func(context.Context, *events.DomainEvent) error { return publisherError },
	)

	gotResult, err := executor.Execute(context.Background(), id, func(*executorTestModel) *result.AggregateResult {
		return newExecutorTestResult(actedOn, resulting, result.Success)
	})
	if gotResult != nil {
		t.Fatalf("Execute() result = %#v, want nil after publisher error", gotResult)
	}
	if !errors.Is(err, publisherError) {
		t.Fatalf("Execute() error = %v, want wrapped publisher error", err)
	}
	if err == publisherError {
		t.Fatal("Execute() returned publisher error without execution context")
	}
}

func TestAggregateExecutorWaitsForSynchronousPublisher(t *testing.T) {
	id := uuid.New()
	actedOn := &executorTestModel{id: id, version: 8}
	resulting := &executorTestModel{id: id, version: 9}
	domainResult := newExecutorTestResult(actedOn, resulting, result.Success)
	publisherStarted := make(chan struct{})
	releasePublisher := make(chan struct{})
	publishCalls := 0
	executor := newAggregateExecutorForTest(
		t,
		&executorFakeRepository[*executorTestModel]{},
		func(context.Context, *events.DomainEvent) error {
			publishCalls++
			close(publisherStarted)
			<-releasePublisher
			return nil
		},
	)

	type executionResponse struct {
		result *result.AggregateResult
		err    error
	}
	done := make(chan executionResponse, 1)
	go func() {
		gotResult, err := executor.Execute(context.Background(), id, func(*executorTestModel) *result.AggregateResult {
			return domainResult
		})
		done <- executionResponse{result: gotResult, err: err}
	}()

	select {
	case <-publisherStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("Execute() did not enter PublishFunc")
	}

	var earlyResponse *executionResponse
	select {
	case response := <-done:
		earlyResponse = &response
	case <-time.After(50 * time.Millisecond):
	}
	close(releasePublisher)
	if earlyResponse != nil {
		t.Fatalf("Execute() returned before PublishFunc completed: %#v", earlyResponse)
	}

	select {
	case response := <-done:
		if response.err != nil {
			t.Fatalf("Execute() error = %v, want nil", response.err)
		}
		if response.result != domainResult {
			t.Fatalf("Execute() result = %#v, want original domain result", response.result)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Execute() did not return after PublishFunc completed")
	}
	if publishCalls != 1 {
		t.Fatalf("PublishFunc() calls = %d, want 1", publishCalls)
	}
}

func TestAggregateExecutorConcurrentCallsDoNotCrossResultsOrEvents(t *testing.T) {
	const callCount = 24

	type expectation struct {
		actedOnVersion   int64
		resultingVersion int64
		correlationID    uuid.UUID
	}
	expected := make(map[uuid.UUID]expectation, callCount)
	models := make(map[uuid.UUID]*executorTestModel, callCount)
	releases := make(map[uuid.UUID]chan struct{}, callCount)
	for index := 0; index < callCount; index++ {
		id := uuid.New()
		actedOnVersion := int64(100 + index)
		models[id] = &executorTestModel{
			id:            id,
			version:       actedOnVersion,
			correlationID: uuid.New(),
			commandName:   fmt.Sprintf("Command-%d", index),
			subjectName:   "ConcurrentSubject",
		}
		expected[id] = expectation{
			actedOnVersion:   actedOnVersion,
			resultingVersion: actedOnVersion + 1000,
			correlationID:    models[id].correlationID,
		}
		releases[id] = make(chan struct{})
	}
	defer func() {
		for _, release := range releases {
			select {
			case <-release:
			default:
				close(release)
			}
		}
	}()

	repository := &executorFakeRepository[*executorTestModel]{
		getByID: func(_ context.Context, id uuid.UUID) ([]*executorTestModel, error) {
			return []*executorTestModel{models[id]}, nil
		},
	}
	var publishedMutex sync.Mutex
	var published []*events.DomainEvent
	executor := newAggregateExecutorForTest(
		t,
		repository,
		func(_ context.Context, event *events.DomainEvent) error {
			publishedMutex.Lock()
			published = append(published, event)
			publishedMutex.Unlock()
			return nil
		},
	)

	started := make(chan struct{}, callCount)
	type executionResponse struct {
		id     uuid.UUID
		result *result.AggregateResult
		err    error
	}
	done := make(chan executionResponse, callCount)
	for id := range models {
		id := id
		go func() {
			gotResult, err := executor.Execute(context.Background(), id, func(actedOn *executorTestModel) *result.AggregateResult {
				started <- struct{}{}
				<-releases[id]
				resulting := &executorTestModel{
					id:            actedOn.id,
					version:       actedOn.version + 1000,
					correlationID: actedOn.correlationID,
					commandName:   actedOn.commandName,
					subjectName:   actedOn.subjectName,
				}
				return newExecutorTestResult(actedOn, resulting, result.Success)
			})
			done <- executionResponse{id: id, result: gotResult, err: err}
		}()
	}

	for index := 0; index < callCount; index++ {
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatalf("only %d of %d operations started", index, callCount)
		}
	}
	for index := len(models) - 1; index >= 0; index-- {
		for id, release := range releases {
			if models[id].version == int64(100+index) {
				close(release)
				break
			}
		}
	}

	for completed := 0; completed < callCount; completed++ {
		select {
		case response := <-done:
			if response.err != nil {
				t.Fatalf("Execute(%v) error = %v, want nil", response.id, response.err)
			}
			want := expected[response.id]
			if response.result == nil || response.result.OperationData == nil {
				t.Fatalf("Execute(%v) result = %#v, want operation data", response.id, response.result)
			}
			aggregate := response.result.OperationData.Aggregate
			model := response.result.OperationData.Model
			if aggregate.ID() != response.id || aggregate.Version() != want.actedOnVersion {
				t.Fatalf("Execute(%v) acted-on model = (%v, %d), want (%v, %d)", response.id, aggregate.ID(), aggregate.Version(), response.id, want.actedOnVersion)
			}
			if model.ID() != response.id || model.Version() != want.resultingVersion {
				t.Fatalf("Execute(%v) resulting model = (%v, %d), want (%v, %d)", response.id, model.ID(), model.Version(), response.id, want.resultingVersion)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("only %d of %d Execute calls completed", completed, callCount)
		}
	}

	publishedMutex.Lock()
	publishedSnapshot := append([]*events.DomainEvent(nil), published...)
	publishedMutex.Unlock()
	if len(publishedSnapshot) != callCount {
		t.Fatalf("PublishFunc() calls = %d, want %d", len(publishedSnapshot), callCount)
	}
	eventsByID := make(map[uuid.UUID][]*events.DomainEvent, callCount)
	for _, event := range publishedSnapshot {
		eventsByID[event.ID()] = append(eventsByID[event.ID()], event)
	}
	for id, want := range expected {
		matching := eventsByID[id]
		if len(matching) != 1 {
			t.Fatalf("published events for %v = %d, want 1", id, len(matching))
		}
		event := matching[0]
		if event.Version() != want.actedOnVersion {
			t.Errorf("event %v acted-on version = %d, want %d", id, event.Version(), want.actedOnVersion)
		}
		if event.Command == nil || event.Command.Version() != want.resultingVersion {
			t.Errorf("event %v command = %#v, want resulting version %d", id, event.Command, want.resultingVersion)
		}
		if event.CorrelationToken() != want.correlationID {
			t.Errorf("event %v correlation token = %v, want %v", id, event.CorrelationToken(), want.correlationID)
		}
	}
}

func TestAggregateExecutorPropagatesContextCancellation(t *testing.T) {
	t.Run("repository", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		repository := &executorFakeRepository[*executorTestModel]{
			getByID: func(context.Context, uuid.UUID) ([]*executorTestModel, error) {
				cancel()
				return nil, ctx.Err()
			},
		}
		executor := newAggregateExecutorForTest(t, repository, nil)
		operationCalled := false
		gotResult, err := executor.Execute(ctx, uuid.New(), func(*executorTestModel) *result.AggregateResult {
			operationCalled = true
			return &result.AggregateResult{ResultStatus: result.Exception}
		})
		if gotResult != nil {
			t.Fatalf("Execute() result = %#v, want nil", gotResult)
		}
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Execute() error = %v, want context.Canceled", err)
		}
		if operationCalled {
			t.Fatal("operation called after context cancellation")
		}
	})

	t.Run("publisher", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		id := uuid.New()
		executor := newAggregateExecutorForTest(
			t,
			&executorFakeRepository[*executorTestModel]{},
			func(publishContext context.Context, _ *events.DomainEvent) error {
				cancel()
				return publishContext.Err()
			},
		)
		gotResult, err := executor.Execute(ctx, id, func(*executorTestModel) *result.AggregateResult {
			return newExecutorTestResult(
				&executorTestModel{id: id, version: 1},
				&executorTestModel{id: id, version: 2},
				result.Success,
			)
		})
		if gotResult != nil {
			t.Fatalf("Execute() result = %#v, want nil", gotResult)
		}
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Execute() error = %v, want context.Canceled", err)
		}
	})
}

func newAggregateExecutorForTest(
	t *testing.T,
	repository repository.AnemicModelRepository[*executorTestModel],
	publish PublishFunc,
) *AggregateExecutor[*executorTestModel] {
	t.Helper()
	if publish == nil {
		publish = func(context.Context, *events.DomainEvent) error { return nil }
	}
	executor, err := NewAggregateExecutor(
		repository,
		func(id uuid.UUID) *executorTestModel { return &executorTestModel{id: id} },
		publish,
	)
	if err != nil {
		t.Fatalf("NewAggregateExecutor() error = %v, want nil", err)
	}
	return executor
}

func newExecutorTestResult(
	actedOn *executorTestModel,
	resulting *executorTestModel,
	status result.DomainOperationResult,
) *result.AggregateResult {
	return &result.AggregateResult{
		OperationData:  result.NewOperationData(actedOn, resulting),
		BoundedContext: definition.NewBoundedContextDescription("ExecutorTests", 1),
		ResultStatus:   status,
	}
}
