package postgres

import (
	"errors"
	"fmt"
	"time"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/serialization"
)

var (
	// ErrValueObjectRegistryRequired reports non-empty changed value objects
	// without an explicitly supplied registry.
	ErrValueObjectRegistryRequired = errors.New("postgres: value object registry is required for non-empty changed value objects")
	// ErrInvalidResultStatus reports a result outside the DomainOperationResult enum.
	ErrInvalidResultStatus = errors.New("postgres: invalid domain operation result status")
)

// DomainEventSerializer converts domain events to and from outbox envelopes.
// The registry is explicit so value-object types and aliases never need dynamic
// type loading. Its zero value supports events without changed value objects.
type DomainEventSerializer struct {
	registry *serialization.Registry
}

// NewDomainEventSerializer creates a serializer using the registry in options.
// A nil registry is valid for empty value-object maps and rejects non-empty maps.
func NewDomainEventSerializer(options Options) *DomainEventSerializer {
	return &DomainEventSerializer{registry: options.ValueObjectRegistry}
}

// ToEnvelope конвертирует доменное событие в Envelope для записи в outbox.
// It retains its original signature for compatibility and uses an empty
// registry; use ToEnvelopeWithRegistry or DomainEventSerializer for typed VO-s.
func ToEnvelope(event *events.DomainEvent) (*Envelope, error) {
	return ToEnvelopeWithRegistry(event, nil)
}

// ToEnvelopeWithRegistry converts a domain event using explicitly registered
// value-object aliases. Version is the acted-on aggregate version, while
// CommandVersion is the resulting version carried by the command metadata.
func ToEnvelopeWithRegistry(event *events.DomainEvent, registry *serialization.Registry) (*Envelope, error) {
	return NewDomainEventSerializer(Options{ValueObjectRegistry: registry}).ToEnvelope(event)
}

// ToEnvelope converts a domain event to an outbox envelope.
func (s *DomainEventSerializer) ToEnvelope(event *events.DomainEvent) (*Envelope, error) {
	if event == nil {
		return nil, errors.New("postgres: serialize domain event: event is nil")
	}
	if event.Command == nil {
		return nil, errors.New("postgres: serialize domain event: command is nil")
	}
	resultName, err := formatResultStatus(event.ResultStatus)
	if err != nil {
		return nil, err
	}

	registry := s.valueObjectRegistry()
	if len(event.ChangedValueObjects) > 0 && registry == nil {
		return nil, ErrValueObjectRegistryRequired
	}
	voJSON, err := serialization.NewJSONEnvelopeSerializer(registry).Serialize(event.ChangedValueObjects)
	if err != nil {
		return nil, fmt.Errorf("postgres: serialize changed value objects: %w", err)
	}

	return &Envelope{
		BoundedContext:          event.BoundedContextName,
		ContextName:             event.ContextName,
		AggregateID:             event.AggregateID,
		Version:                 event.Ver,
		CorrelationToken:        event.Command.CorrToken,
		CommandName:             event.Command.CmdName,
		SubjectName:             event.Command.SubjName,
		CommandVersion:          event.Command.Ver,
		ChangedValueObjectsJSON: string(voJSON),
		MsVersion:               event.MsVersion,
		Result:                  resultName,
		Reason:                  event.ResultReason,
		CreatedAt:               time.Now().UTC(),
	}, nil
}

// FromEnvelope reconstructs a domain event using explicitly registered
// value-object factories. Both v1 and explicitly mapped legacy aliases are
// accepted; malformed JSON and trailing input are rejected by the serializer.
func FromEnvelope(envelope *Envelope, registry *serialization.Registry) (*events.DomainEvent, error) {
	return NewDomainEventSerializer(Options{ValueObjectRegistry: registry}).FromEnvelope(envelope)
}

// FromEnvelope reconstructs a domain event from an outbox envelope.
func (s *DomainEventSerializer) FromEnvelope(envelope *Envelope) (*events.DomainEvent, error) {
	if envelope == nil {
		return nil, errors.New("postgres: deserialize domain event: envelope is nil")
	}
	status, err := parseResultStatus(envelope.Result)
	if err != nil {
		return nil, err
	}

	registry := s.valueObjectRegistry()
	changed, err := serialization.NewJSONEnvelopeSerializer(registry).DeserializeWithLegacy(
		[]byte(envelope.ChangedValueObjectsJSON),
	)
	if err != nil {
		if registry == nil && errors.Is(err, serialization.ErrUnknownAlias) {
			return nil, fmt.Errorf("postgres: deserialize changed value objects: %w: %v", ErrValueObjectRegistryRequired, err)
		}
		return nil, fmt.Errorf("postgres: deserialize changed value objects: %w", err)
	}

	return &events.DomainEvent{
		AggregateID:         envelope.AggregateID,
		Ver:                 envelope.Version,
		Command:             events.NewCommandToAggregate(envelope.CorrelationToken, envelope.CommandName, envelope.SubjectName, envelope.CommandVersion),
		ChangedValueObjects: changed,
		BoundedContextName:  envelope.BoundedContext,
		ContextName:         envelope.ContextName,
		MsVersion:           envelope.MsVersion,
		ResultStatus:        status,
		ResultReason:        envelope.Reason,
	}, nil
}

func (s *DomainEventSerializer) valueObjectRegistry() *serialization.Registry {
	if s == nil {
		return nil
	}
	return s.registry
}

func formatResultStatus(status result.DomainOperationResult) (string, error) {
	switch status {
	case result.Success, result.WithWarnings, result.Exception:
		return status.String(), nil
	default:
		return "", fmt.Errorf("%w: %d", ErrInvalidResultStatus, status)
	}
}

func parseResultStatus(value string) (result.DomainOperationResult, error) {
	switch value {
	case "Success":
		return result.Success, nil
	case "WithWarnings":
		return result.WithWarnings, nil
	case "Exception":
		return result.Exception, nil
	default:
		return result.Success, fmt.Errorf("%w: %q", ErrInvalidResultStatus, value)
	}
}
