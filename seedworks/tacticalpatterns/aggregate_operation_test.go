package tacticalpatterns_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/definition"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/invariants"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
)

type operationModel struct {
	id               uuid.UUID
	version          int64
	correlationToken uuid.UUID
	commandName      string
	subjectName      string
	valueObjects     map[string]any
}

func (m *operationModel) ID() uuid.UUID               { return m.id }
func (m *operationModel) Version() int64              { return m.version }
func (m *operationModel) CorrelationToken() uuid.UUID { return m.correlationToken }
func (m *operationModel) CommandName() string         { return m.commandName }
func (m *operationModel) SubjectName() string         { return m.subjectName }
func (m *operationModel) Invariants() map[string]any  { return m.GetValueObjects() }
func (m *operationModel) GetValueObjects() map[string]any {
	valueObjects := make(map[string]any, len(m.valueObjects))
	for name, value := range m.valueObjects {
		valueObjects[name] = value
	}
	return valueObjects
}

type operationSpec struct {
	satisfied        bool
	reason           string
	domainResult     result.DomainOperationResult
	calls            *int
	domainResultCall *int
}

func (s *operationSpec) IsSatisfiedBy(*result.OperationData) bool {
	if s.calls != nil {
		(*s.calls)++
	}
	return s.satisfied
}

func (s *operationSpec) Reason() string {
	return s.reason
}

func (s *operationSpec) DomainResult() result.DomainOperationResult {
	if s.domainResultCall != nil {
		(*s.domainResultCall)++
	}
	return s.domainResult
}

type operationPinCandidate struct {
	Value string `json:"value"`
}

type operationCurrentPinMatchesSpec struct {
	candidate operationPinCandidate
	expected  string
}

func (s operationCurrentPinMatchesSpec) IsSatisfiedBy(data *result.OperationData) bool {
	return data.Aggregate != nil && s.candidate.Value == s.expected
}

func (s operationCurrentPinMatchesSpec) Reason() string {
	return "Current PIN is invalid"
}

func (s operationCurrentPinMatchesSpec) DomainResult() result.DomainOperationResult {
	return result.Exception
}

type operationRepository struct {
	models []*operationModel
}

func (r operationRepository) GetByID(context.Context, uuid.UUID) ([]*operationModel, error) {
	return r.models, nil
}

func (r operationRepository) GetByIDAndVersion(context.Context, uuid.UUID, int64) (*operationModel, error) {
	return nil, nil
}

func (r operationRepository) GetByCorrelationToken(context.Context, uuid.UUID) (*operationModel, error) {
	return nil, nil
}

func TestAggregateOperationCommandWarningAndValidStateReturnsPublishableWarnings(t *testing.T) {
	aggregate, model, bc := operationPair()

	got := tacticalpatterns.Commit(aggregate, model, bc).
		ValidateCommand(failingOperationSpec(result.WithWarnings, "command warning")).
		ValidateState(passingOperationSpec()).
		ToAggregateResult()

	requireOperationResult(t, got, result.WithWarnings, []string{"command warning"})
	if got.BoundedContext != bc {
		t.Fatalf("BoundedContext = %#v, want %#v", got.BoundedContext, bc)
	}
	if got.OperationData.Aggregate != aggregate || got.OperationData.Model != model {
		t.Fatal("OperationData does not retain the committed aggregate and model")
	}
	event, err := events.NewDomainEventFromResultChecked(got)
	if err != nil {
		t.Fatalf("NewDomainEventFromResultChecked() error = %v, want publishable warnings", err)
	}
	if event == nil || event.ResultStatus != result.WithWarnings {
		t.Fatalf("event = %#v, want WithWarnings event", event)
	}
}

func TestAggregateOperationCommandExceptionSkipsStateAndForbidsEvent(t *testing.T) {
	aggregate, model, bc := operationPair()
	stateCalls := 0
	state := passingOperationSpec()
	state.calls = &stateCalls

	got := tacticalpatterns.Commit(aggregate, model, bc).
		ValidateCommand(failingOperationSpec(result.Exception, "command blocked")).
		ValidateState(state).
		ToAggregateResult()

	requireOperationResult(t, got, result.Exception, []string{"command blocked"})
	if stateCalls != 0 {
		t.Fatalf("state IsSatisfiedBy() calls = %d, want 0", stateCalls)
	}
	event, err := events.NewDomainEventFromResultChecked(got)
	if !errors.Is(err, events.ErrAggregateResultNotPublishable) {
		t.Fatalf("event error = %v, want ErrAggregateResultNotPublishable", err)
	}
	if event != nil {
		t.Fatalf("event = %#v, want nil for Exception", event)
	}
}

func TestAggregateOperationStateExceptionDominatesCommandWarning(t *testing.T) {
	aggregate, model, bc := operationPair()

	got := tacticalpatterns.Commit(aggregate, model, bc).
		ValidateCommand(failingOperationSpec(result.WithWarnings, "command warning")).
		ValidateState(failingOperationSpec(result.Exception, "state invalid")).
		ToAggregateResult()

	requireOperationResult(t, got, result.Exception, []string{"state invalid"})
}

func TestAggregateOperationWithoutCommandValidationAllowsStateAssertion(t *testing.T) {
	aggregate, model, bc := operationPair()

	got := tacticalpatterns.Commit(aggregate, model, bc).
		WithoutCommandValidation().
		ValidateState(passingOperationSpec()).
		ToAggregateResult()

	requireOperationResult(t, got, result.Success, nil)
}

func TestAggregateOperationWithoutStateAssertionsCompletesAfterCommandValidation(t *testing.T) {
	aggregate, model, bc := operationPair()

	got := tacticalpatterns.Commit(aggregate, model, bc).
		ValidateCommand(passingOperationSpec()).
		WithoutStateAssertions()

	requireOperationResult(t, got, result.Success, nil)
}

func TestAggregateOperationWithoutCommandAndStateRulesReturnsSuccess(t *testing.T) {
	aggregate, model, bc := operationPair()

	got := tacticalpatterns.Commit(aggregate, model, bc).
		WithoutCommandValidation().
		WithoutStateAssertions()

	requireOperationResult(t, got, result.Success, nil)
}

func TestAggregateOperationWithoutValidationReturnsExplicitPublishableSuccess(t *testing.T) {
	aggregate, model, bc := operationPair()

	got := tacticalpatterns.Commit(aggregate, model, bc).WithoutValidation()

	requireOperationResult(t, got, result.Success, nil)
	event, err := events.NewDomainEventFromResultChecked(got)
	if err != nil {
		t.Fatalf("NewDomainEventFromResultChecked() error = %v, want explicit success to publish", err)
	}
	if event == nil || event.ResultStatus != result.Success {
		t.Fatalf("event = %#v, want Success event", event)
	}
}

func TestAggregateOperationEvaluatesEachSpecificationExactlyOnceAtTerminal(t *testing.T) {
	aggregate, model, bc := operationPair()
	commandCalls := 0
	stateCalls := 0
	command := passingOperationSpec()
	command.calls = &commandCalls
	state := passingOperationSpec()
	state.calls = &stateCalls

	commandBuilder := tacticalpatterns.Commit(aggregate, model, bc).ValidateCommand(command)
	stateBuilder := commandBuilder.ValidateState(state)
	if commandCalls != 0 || stateCalls != 0 {
		t.Fatalf("specifications evaluated before terminal: command = %d, state = %d", commandCalls, stateCalls)
	}

	got := stateBuilder.ToAggregateResult()

	requireOperationResult(t, got, result.Success, nil)
	if commandCalls != 1 {
		t.Errorf("command IsSatisfiedBy() calls = %d, want 1", commandCalls)
	}
	if stateCalls != 1 {
		t.Errorf("state IsSatisfiedBy() calls = %d, want 1", stateCalls)
	}
}

func TestAggregateOperationEvaluatesAllCommandsAfterCommandException(t *testing.T) {
	aggregate, model, bc := operationPair()
	firstCalls := 0
	warningCalls := 0
	lastCalls := 0
	stateCalls := 0
	first := failingOperationSpec(result.Exception, "first blocked")
	first.calls = &firstCalls
	warning := failingOperationSpec(result.WithWarnings, "warning excluded")
	warning.calls = &warningCalls
	last := failingOperationSpec(result.Exception, "last blocked")
	last.calls = &lastCalls
	state := passingOperationSpec()
	state.calls = &stateCalls

	got := tacticalpatterns.Commit(aggregate, model, bc).
		ValidateCommand(first).
		ValidateCommand(warning).
		ValidateCommand(last).
		ValidateState(state).
		ToAggregateResult()

	requireOperationResult(t, got, result.Exception, []string{"first blocked", "last blocked"})
	for name, calls := range map[string]int{
		"first command":   firstCalls,
		"warning command": warningCalls,
		"last command":    lastCalls,
	} {
		if calls != 1 {
			t.Errorf("%s IsSatisfiedBy() calls = %d, want 1", name, calls)
		}
	}
	if stateCalls != 0 {
		t.Errorf("state IsSatisfiedBy() calls = %d, want 0", stateCalls)
	}
}

func TestAggregateOperationCombinesWarningsInRegistrationOrder(t *testing.T) {
	aggregate, model, bc := operationPair()

	got := tacticalpatterns.Commit(aggregate, model, bc).
		ValidateCommand(failingOperationSpec(result.WithWarnings, "command warning")).
		ValidateState(failingOperationSpec(result.WithWarnings, "first state warning")).
		ValidateState(failingOperationSpec(result.WithWarnings, "second state warning")).
		ToAggregateResult()

	requireOperationResult(t, got, result.WithWarnings, []string{
		"command warning",
		"first state warning",
		"second state warning",
	})
}

func TestAggregateOperationInputAwareValidatorDoesNotLeakCandidate(t *testing.T) {
	const secret = "input-only-secret-9f827"

	t.Run("failed validation", func(t *testing.T) {
		aggregate, model, bc := operationPair()
		spec := operationCurrentPinMatchesSpec{
			candidate: operationPinCandidate{Value: secret},
			expected:  "a-different-pin",
		}

		got := tacticalpatterns.Commit(aggregate, model, bc).
			ValidateCommand(spec).
			WithoutStateAssertions()

		requireOperationResult(t, got, result.Exception, []string{"Current PIN is invalid"})
		requireNoCandidateValue(t, got.OperationData.GetChangedValueObjects(), secret)
		event, err := events.NewDomainEventFromResultChecked(got)
		if !errors.Is(err, events.ErrAggregateResultNotPublishable) || event != nil {
			t.Fatalf("event = %#v, error = %v; want no event for failed validation", event, err)
		}
	})

	t.Run("publishable validation and serialized event", func(t *testing.T) {
		aggregate, model, bc := operationPair()
		spec := operationCurrentPinMatchesSpec{
			candidate: operationPinCandidate{Value: secret},
			expected:  secret,
		}

		got := tacticalpatterns.Commit(aggregate, model, bc).
			ValidateCommand(spec).
			WithoutStateAssertions()

		requireOperationResult(t, got, result.Success, nil)
		changed := got.OperationData.GetChangedValueObjects()
		requireNoCandidateValue(t, changed, secret)
		event, err := events.NewDomainEventFromResultChecked(got)
		if err != nil {
			t.Fatalf("NewDomainEventFromResultChecked() error = %v", err)
		}
		requireNoCandidateValue(t, event.ChangedValueObjects, secret)
		serialized, err := json.Marshal(event)
		if err != nil {
			t.Fatalf("json.Marshal(event) error = %v", err)
		}
		if strings.Contains(string(serialized), secret) {
			t.Fatalf("serialized event contains input-only candidate: %s", serialized)
		}
	})
}

func TestAggregateOperationNilSpecificationsAreDomainFailures(t *testing.T) {
	var nilInterface invariants.BusinessOperationSpecification
	var typedNil *operationSpec
	for _, test := range []struct {
		name string
		spec invariants.BusinessOperationSpecification
	}{
		{name: "nil interface", spec: nilInterface},
		{name: "typed nil", spec: typedNil},
	} {
		t.Run("command "+test.name, func(t *testing.T) {
			aggregate, model, bc := operationPair()
			stateCalls := 0
			state := passingOperationSpec()
			state.calls = &stateCalls

			got := tacticalpatterns.Commit(aggregate, model, bc).
				ValidateCommand(test.spec).
				ValidateState(state).
				ToAggregateResult()

			requireOperationResult(t, got, result.Exception, []string{"specification is nil"})
			if stateCalls != 0 {
				t.Errorf("state IsSatisfiedBy() calls = %d, want 0", stateCalls)
			}
		})

		t.Run("state "+test.name, func(t *testing.T) {
			aggregate, model, bc := operationPair()

			got := tacticalpatterns.Commit(aggregate, model, bc).
				WithoutCommandValidation().
				ValidateState(test.spec).
				ToAggregateResult()

			requireOperationResult(t, got, result.Exception, []string{"specification is nil"})
		})
	}
}

func TestAggregateOperationFailedSpecificationDeclaringSuccessPanics(t *testing.T) {
	t.Run("command", func(t *testing.T) {
		aggregate, model, bc := operationPair()
		invalid := failingOperationSpec(result.Success, "invalid success failure")
		requireOperationPanic(t, "declares Success", func() {
			tacticalpatterns.Commit(aggregate, model, bc).
				ValidateCommand(invalid).
				WithoutStateAssertions()
		})
	})

	t.Run("state", func(t *testing.T) {
		aggregate, model, bc := operationPair()
		invalid := failingOperationSpec(result.Success, "invalid success failure")
		requireOperationPanic(t, "declares Success", func() {
			tacticalpatterns.Commit(aggregate, model, bc).
				WithoutCommandValidation().
				ValidateState(invalid).
				ToAggregateResult()
		})
	})
}

func TestAggregateOperationPassingSpecificationMayDeclareSuccess(t *testing.T) {
	aggregate, model, bc := operationPair()
	command := passingOperationSpec()
	command.domainResult = result.Success
	state := passingOperationSpec()
	state.domainResult = result.Success

	got := tacticalpatterns.Commit(aggregate, model, bc).
		ValidateCommand(command).
		ValidateState(state).
		ToAggregateResult()

	requireOperationResult(t, got, result.Success, nil)
}

func TestAggregateOperationUnknownSeverityFailsClosed(t *testing.T) {
	const unknown = result.DomainOperationResult(99)

	t.Run("command blocks state", func(t *testing.T) {
		aggregate, model, bc := operationPair()
		stateCalls := 0
		state := passingOperationSpec()
		state.calls = &stateCalls

		got := tacticalpatterns.Commit(aggregate, model, bc).
			ValidateCommand(failingOperationSpec(unknown, "unknown command severity")).
			ValidateState(state).
			ToAggregateResult()

		requireOperationResult(t, got, result.Exception, []string{"unknown command severity"})
		if stateCalls != 0 {
			t.Errorf("state IsSatisfiedBy() calls = %d, want 0", stateCalls)
		}
	})

	t.Run("state dominates warnings", func(t *testing.T) {
		aggregate, model, bc := operationPair()

		got := tacticalpatterns.Commit(aggregate, model, bc).
			ValidateCommand(failingOperationSpec(result.WithWarnings, "command warning")).
			ValidateState(failingOperationSpec(unknown, "unknown state severity")).
			ToAggregateResult()

		requireOperationResult(t, got, result.Exception, []string{"unknown state severity"})
	})
}

func TestAggregateOperationCommitRejectsNilModels(t *testing.T) {
	aggregate, model, bc := operationPair()
	var typedNil *operationModel

	for _, test := range []struct {
		name          string
		aggregate     *operationModel
		model         *operationModel
		panicContains string
	}{
		{name: "nil aggregate", aggregate: nil, model: model, panicContains: "aggregate is nil"},
		{name: "nil model", aggregate: aggregate, model: nil, panicContains: "model is nil"},
		{name: "typed nil aggregate", aggregate: typedNil, model: model, panicContains: "aggregate is nil"},
		{name: "typed nil model", aggregate: aggregate, model: typedNil, panicContains: "model is nil"},
	} {
		t.Run(test.name, func(t *testing.T) {
			requireOperationPanic(t, test.panicContains, func() {
				tacticalpatterns.Commit(test.aggregate, test.model, bc)
			})
		})
	}
}

func TestAggregateOperationRejectsInvalidBuilderStages(t *testing.T) {
	for _, test := range []struct {
		name          string
		panicContains string
		act           func(*operationModel, *operationModel, definition.BoundedContextDescription)
	}{
		{
			name:          "state without command decision",
			panicContains: "WithoutCommandValidation",
			act: func(aggregate, model *operationModel, bc definition.BoundedContextDescription) {
				tacticalpatterns.Commit(aggregate, model, bc).ValidateState(passingOperationSpec())
			},
		},
		{
			name:          "without state before command decision",
			panicContains: "WithoutCommandValidation",
			act: func(aggregate, model *operationModel, bc definition.BoundedContextDescription) {
				tacticalpatterns.Commit(aggregate, model, bc).WithoutStateAssertions()
			},
		},
		{
			name:          "without command after validator",
			panicContains: "already registered",
			act: func(aggregate, model *operationModel, bc definition.BoundedContextDescription) {
				tacticalpatterns.Commit(aggregate, model, bc).
					ValidateCommand(passingOperationSpec()).
					WithoutCommandValidation()
			},
		},
		{
			name:          "without validation discards command",
			panicContains: "cannot discard",
			act: func(aggregate, model *operationModel, bc definition.BoundedContextDescription) {
				tacticalpatterns.Commit(aggregate, model, bc).
					ValidateCommand(passingOperationSpec()).
					WithoutValidation()
			},
		},
		{
			name:          "terminal without state assertions",
			panicContains: "No state assertions",
			act: func(aggregate, model *operationModel, bc definition.BoundedContextDescription) {
				tacticalpatterns.Commit(aggregate, model, bc).
					WithoutCommandValidation().
					ToAggregateResult()
			},
		},
		{
			name:          "without state discards assertion",
			panicContains: "cannot discard",
			act: func(aggregate, model *operationModel, bc definition.BoundedContextDescription) {
				tacticalpatterns.Commit(aggregate, model, bc).
					WithoutCommandValidation().
					ValidateState(passingOperationSpec()).
					WithoutStateAssertions()
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			aggregate, model, bc := operationPair()
			requireOperationPanic(t, test.panicContains, func() {
				test.act(aggregate, model, bc)
			})
		})
	}
}

func TestAggregateOperationZeroValueBuildersPanic(t *testing.T) {
	var command tacticalpatterns.CommandValidationBuilder
	requireOperationPanic(t, "Commit", func() {
		command.WithoutValidation()
	})

	var state tacticalpatterns.StateValidationBuilder
	requireOperationPanic(t, "Commit", func() {
		state.WithoutStateAssertions()
	})
}

func TestAggregateOperationBuilderBranchesDoNotShareAppendedSpecs(t *testing.T) {
	t.Run("command", func(t *testing.T) {
		aggregate, model, bc := operationPair()
		base := tacticalpatterns.Commit(aggregate, model, bc).
			ValidateCommand(passingOperationSpec()).
			ValidateCommand(passingOperationSpec()).
			ValidateCommand(passingOperationSpec())
		left := base.ValidateCommand(failingOperationSpec(result.WithWarnings, "left command"))
		right := base.ValidateCommand(failingOperationSpec(result.WithWarnings, "right command"))

		requireOperationResult(t, left.WithoutStateAssertions(), result.WithWarnings, []string{"left command"})
		requireOperationResult(t, right.WithoutStateAssertions(), result.WithWarnings, []string{"right command"})
	})

	t.Run("state", func(t *testing.T) {
		aggregate, model, bc := operationPair()
		base := tacticalpatterns.Commit(aggregate, model, bc).
			ValidateCommand(passingOperationSpec()).
			ValidateState(passingOperationSpec()).
			ValidateState(passingOperationSpec()).
			ValidateState(passingOperationSpec())
		left := base.ValidateState(failingOperationSpec(result.WithWarnings, "left state"))
		right := base.ValidateState(failingOperationSpec(result.WithWarnings, "right state"))

		requireOperationResult(t, left.ToAggregateResult(), result.WithWarnings, []string{"left state"})
		requireOperationResult(t, right.ToAggregateResult(), result.WithWarnings, []string{"right state"})
	})
}

func TestAggregateOperationBuilderResultFitsAggregateExecutor(t *testing.T) {
	aggregate, _, bc := operationPair()
	repository := operationRepository{models: []*operationModel{aggregate}}
	publishCalls := 0
	var published *events.DomainEvent
	executor, err := tacticalpatterns.NewAggregateExecutor[*operationModel](
		repository,
		func(id uuid.UUID) *operationModel { return &operationModel{id: id} },
		func(_ context.Context, event *events.DomainEvent) error {
			publishCalls++
			published = event
			return nil
		},
	)
	if err != nil {
		t.Fatalf("NewAggregateExecutor() error = %v", err)
	}

	got, err := executor.Execute(context.Background(), aggregate.id, func(actedOn *operationModel) *result.AggregateResult {
		model := &operationModel{
			id:               actedOn.id,
			version:          actedOn.version + 1,
			correlationToken: actedOn.correlationToken,
			commandName:      actedOn.commandName,
			subjectName:      actedOn.subjectName,
			valueObjects:     map[string]any{"displayName": "after", "unchanged": "same"},
		}
		return tacticalpatterns.Commit(actedOn, model, bc).
			ValidateCommand(passingOperationSpec()).
			ValidateState(passingOperationSpec()).
			ToAggregateResult()
	})

	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	requireOperationResult(t, got, result.Success, nil)
	if publishCalls != 1 || published == nil {
		t.Fatalf("publish calls = %d, event = %#v; want one event", publishCalls, published)
	}
	if published.ContextName != bc.ContextName || published.MsVersion != bc.MicroserviceVersion {
		t.Errorf("event bounded context = (%q, %d), want (%q, %d)",
			published.ContextName, published.MsVersion, bc.ContextName, bc.MicroserviceVersion)
	}
}

func operationPair() (*operationModel, *operationModel, definition.BoundedContextDescription) {
	id := uuid.New()
	token := uuid.New()
	aggregate := &operationModel{
		id:               id,
		version:          41,
		correlationToken: token,
		commandName:      "RenameOrder",
		subjectName:      "Order",
		valueObjects: map[string]any{
			"displayName": "before",
			"unchanged":   "same",
		},
	}
	model := &operationModel{
		id:               id,
		version:          42,
		correlationToken: token,
		commandName:      "RenameOrder",
		subjectName:      "Order",
		valueObjects: map[string]any{
			"displayName": "after",
			"unchanged":   "same",
		},
	}
	return aggregate, model, definition.NewBoundedContextDescription("Orders", 7)
}

func passingOperationSpec() *operationSpec {
	return &operationSpec{
		satisfied:    true,
		reason:       "not applicable",
		domainResult: result.Exception,
	}
}

func failingOperationSpec(level result.DomainOperationResult, reason string) *operationSpec {
	return &operationSpec{
		satisfied:    false,
		reason:       reason,
		domainResult: level,
	}
}

func requireOperationResult(
	t *testing.T,
	got *result.AggregateResult,
	wantStatus result.DomainOperationResult,
	wantReasons []string,
) {
	t.Helper()
	if got == nil {
		t.Fatal("AggregateResult = nil")
	}
	if got.ResultStatus != wantStatus {
		t.Errorf("ResultStatus = %v, want %v", got.ResultStatus, wantStatus)
	}
	if !slices.Equal(got.Reasons, wantReasons) {
		t.Errorf("Reasons = %#v, want %#v", got.Reasons, wantReasons)
	}
}

func requireOperationPanic(t *testing.T, contains string, act func()) {
	t.Helper()
	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatalf("panic = nil, want panic containing %q", contains)
		}
		if message := fmt.Sprint(recovered); !strings.Contains(message, contains) {
			t.Fatalf("panic = %q, want message containing %q", message, contains)
		}
	}()
	act()
}

func requireNoCandidateValue(t *testing.T, valueObjects map[string]any, secret string) {
	t.Helper()
	for name, value := range valueObjects {
		switch value.(type) {
		case operationPinCandidate, *operationPinCandidate:
			t.Errorf("changed value object %q contains input-only candidate", name)
		}
	}
	serialized, err := json.Marshal(valueObjects)
	if err != nil {
		t.Fatalf("json.Marshal(valueObjects) error = %v", err)
	}
	if strings.Contains(string(serialized), secret) {
		t.Errorf("changed value objects contain input-only secret: %s", serialized)
	}
}
