package events

import (
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/definition"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

type eventTestModel struct {
	id            uuid.UUID
	version       int64
	correlationID uuid.UUID
	commandName   string
	subjectName   string
	valueObjects  map[string]any
}

func (m eventTestModel) ID() uuid.UUID                   { return m.id }
func (m eventTestModel) Version() int64                  { return m.version }
func (m eventTestModel) CorrelationToken() uuid.UUID     { return m.correlationID }
func (m eventTestModel) CommandName() string             { return m.commandName }
func (m eventTestModel) SubjectName() string             { return m.subjectName }
func (m eventTestModel) GetValueObjects() map[string]any { return m.valueObjects }

func TestDomainEventCorrelationTokenWithNilCommand(t *testing.T) {
	event := &DomainEvent{}
	if got := event.CorrelationToken(); got != uuid.Nil {
		t.Fatalf("CorrelationToken() = %v, want uuid.Nil", got)
	}

	var nilEvent *DomainEvent
	if got := nilEvent.CorrelationToken(); got != uuid.Nil {
		t.Fatalf("nil event CorrelationToken() = %v, want uuid.Nil", got)
	}
}

func TestNewDomainEventFromResultCheckedRejectsInvalidInput(t *testing.T) {
	for name, aggregateResult := range invalidAggregateResults() {
		t.Run(name, func(t *testing.T) {
			event, err := NewDomainEventFromResultChecked(aggregateResult)
			if err == nil {
				t.Fatal("NewDomainEventFromResultChecked() error = nil, want explicit validation error")
			}
			if event != nil {
				t.Fatalf("NewDomainEventFromResultChecked() event = %#v, want nil", event)
			}
		})
	}
}

func TestNewDomainEventFromResultInvalidInputLegacyIsSafe(t *testing.T) {
	for name, aggregateResult := range invalidAggregateResults() {
		t.Run(name, func(t *testing.T) {
			if event := NewDomainEventFromResult(aggregateResult); event != nil {
				t.Fatalf("NewDomainEventFromResult() = %#v, want nil", event)
			}
		})
	}
}

func TestNewDomainEventFromResultPreservesOperationContext(t *testing.T) {
	aggregateID := uuid.New()
	modelID := uuid.New()
	aggregateToken := uuid.New()
	modelToken := uuid.New()
	aggregate := eventTestModel{
		id:            aggregateID,
		version:       41,
		correlationID: aggregateToken,
		commandName:   "OldCommand",
		subjectName:   "OldSubject",
		valueObjects: map[string]any{
			"unchanged": "same",
			"changed":   "before",
			"removed":   "old",
		},
	}
	model := eventTestModel{
		id:            modelID,
		version:       42,
		correlationID: modelToken,
		commandName:   "RenameOrder",
		subjectName:   "Order",
		valueObjects: map[string]any{
			"unchanged": "same",
			"changed":   "after",
			"added":     "new",
		},
	}
	aggregateResult := &result.AggregateResult{
		OperationData:  result.NewOperationData(aggregate, model),
		BoundedContext: definition.NewBoundedContextDescription("Orders", 7),
		ResultStatus:   result.WithWarnings,
		Reasons:        []string{"primary reason", "secondary reason"},
	}

	event, err := NewDomainEventFromResultChecked(aggregateResult)
	if err != nil {
		t.Fatalf("NewDomainEventFromResultChecked() error = %v, want nil", err)
	}
	legacyEvent := NewDomainEventFromResult(aggregateResult)
	if !reflect.DeepEqual(event, legacyEvent) {
		t.Fatalf("checked and legacy events differ:\nchecked: %#v\nlegacy:  %#v", event, legacyEvent)
	}
	if event == nil {
		t.Fatal("NewDomainEventFromResultChecked() returned nil for valid input")
	}
	if event.ID() != aggregateID {
		t.Errorf("event ID = %v, want acted-on aggregate ID %v", event.ID(), aggregateID)
	}
	if event.Version() != aggregate.Version() {
		t.Errorf("event Version = %d, want acted-on aggregate version %d", event.Version(), aggregate.Version())
	}
	if event.Command == nil {
		t.Fatal("event Command is nil")
	}
	if event.CorrelationToken() != modelToken {
		t.Errorf("event CorrelationToken = %v, want model token %v", event.CorrelationToken(), modelToken)
	}
	if event.Command.CommandName() != model.CommandName() {
		t.Errorf("command name = %q, want %q", event.Command.CommandName(), model.CommandName())
	}
	if event.Command.SubjectName() != model.SubjectName() {
		t.Errorf("subject name = %q, want %q", event.Command.SubjectName(), model.SubjectName())
	}
	if event.Command.Version() != model.Version() {
		t.Errorf("command Version = %d, want new model version %d", event.Command.Version(), model.Version())
	}
	if event.ContextName != "Orders" || event.BoundedContextName != "Orders" {
		t.Errorf("routing context = (%q, %q), want Orders for both", event.ContextName, event.BoundedContextName)
	}
	if event.MsVersion != 7 {
		t.Errorf("microservice version = %d, want 7", event.MsVersion)
	}
	if event.Result() != result.WithWarnings {
		t.Errorf("event Result = %v, want %v", event.Result(), result.WithWarnings)
	}
	if event.Reason() != "primary reason" {
		t.Errorf("event Reason = %q, want primary reason", event.Reason())
	}
	wantChanged := map[string]any{"changed": "after", "added": "new", "removed": nil}
	if !reflect.DeepEqual(event.ChangedValueObjects, wantChanged) {
		t.Errorf("changed value objects = %#v, want %#v", event.ChangedValueObjects, wantChanged)
	}
}

func TestNewDomainEventFromResultCheckedRejectsNonPublishableResults(t *testing.T) {
	aggregate := eventTestModel{id: uuid.New(), version: 4, valueObjects: map[string]any{}}
	model := eventTestModel{id: aggregate.id, version: 5, valueObjects: map[string]any{"changed": true}}
	for _, status := range []result.DomainOperationResult{result.Exception, result.DomainOperationResult(99)} {
		t.Run(status.String(), func(t *testing.T) {
			aggregateResult := &result.AggregateResult{
				OperationData:  result.NewOperationData(aggregate, model),
				BoundedContext: definition.NewBoundedContextDescription("Orders", 1),
				ResultStatus:   status,
				Reasons:        []string{"not publishable"},
			}
			event, err := NewDomainEventFromResultChecked(aggregateResult)
			if !errors.Is(err, ErrAggregateResultNotPublishable) {
				t.Fatalf("error = %v, want ErrAggregateResultNotPublishable", err)
			}
			if event != nil {
				t.Fatalf("event = %#v, want nil for status %v", event, status)
			}
			if legacyEvent := NewDomainEventFromResult(aggregateResult); legacyEvent != nil {
				t.Fatalf("legacy event = %#v, want nil for status %v", legacyEvent, status)
			}
		})
	}
}

func TestNewDomainEventSnapshotsCommandAndChangedValueObjects(t *testing.T) {
	originalToken := uuid.New()
	command := NewCommandToAggregate(originalToken, "OriginalCommand", "OriginalSubject", 123)
	changed := map[string]any{"name": "original", "removed": nil}
	event := NewDomainEvent(
		uuid.New(),
		10,
		command,
		changed,
		definition.NewBoundedContextDescription("Orders", 3),
		result.Success,
		"",
	)

	if event.Command == command {
		t.Fatal("event retains the caller's command pointer")
	}
	command.CorrToken = uuid.New()
	command.CmdName = "MutatedCommand"
	command.SubjName = "MutatedSubject"
	command.Ver = 999
	changed["name"] = "mutated"
	changed["added"] = "new"
	delete(changed, "removed")

	if event.CorrelationToken() != originalToken {
		t.Errorf("event token changed to %v, want %v", event.CorrelationToken(), originalToken)
	}
	if event.Command.CommandName() != "OriginalCommand" || event.Command.SubjectName() != "OriginalSubject" {
		t.Errorf("event command metadata = (%q, %q), want original values", event.Command.CommandName(), event.Command.SubjectName())
	}
	if event.Command.Version() != 123 {
		t.Errorf("event command version = %d, want 123", event.Command.Version())
	}
	wantChanged := map[string]any{"name": "original", "removed": nil}
	if !reflect.DeepEqual(event.ChangedValueObjects, wantChanged) {
		t.Errorf("event changed value objects = %#v, want snapshot %#v", event.ChangedValueObjects, wantChanged)
	}
}

func invalidAggregateResults() map[string]*result.AggregateResult {
	validModel := eventTestModel{id: uuid.New(), valueObjects: map[string]any{}}
	var typedNilModel *eventTestModel

	return map[string]*result.AggregateResult{
		"nil result":         nil,
		"nil operation data": {},
		"nil aggregate": {
			OperationData: result.NewOperationData(nil, validModel),
		},
		"nil model": {
			OperationData: result.NewOperationData(validModel, nil),
		},
		"typed nil aggregate": {
			OperationData: result.NewOperationData(typedNilModel, validModel),
		},
		"typed nil model": {
			OperationData: result.NewOperationData(validModel, typedNilModel),
		},
	}
}
