package kafka

import (
	"encoding/json"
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
	ErrValueObjectRegistryRequired = errors.New("kafka: value object registry is required for non-empty changed value objects")
	// ErrInvalidResultStatus reports a result outside the DomainOperationResult enum.
	ErrInvalidResultStatus = errors.New("kafka: invalid domain operation result status")
)

// ToEnvelope converts a domain event without changed value objects. Use
// ToEnvelopeWithRegistry when ChangedValueObjects can be non-empty.
func ToEnvelope(event *events.DomainEvent) (*Envelope, error) {
	return ToEnvelopeWithRegistry(event, nil)
}

// ToEnvelopeWithRegistry converts a domain event to its complete transport
// envelope using explicit value-object aliases. Version is the acted-on
// aggregate version; CommandVersion is the version carried by command metadata.
func ToEnvelopeWithRegistry(event *events.DomainEvent, registry *serialization.Registry) (*Envelope, error) {
	if event == nil {
		return nil, errors.New("kafka: serialize domain event: event is nil")
	}
	if event.Command == nil {
		return nil, errors.New("kafka: serialize domain event: command is nil")
	}
	resultName, err := formatKafkaResultStatus(event.ResultStatus)
	if err != nil {
		return nil, err
	}
	if len(event.ChangedValueObjects) > 0 && registry == nil {
		return nil, ErrValueObjectRegistryRequired
	}
	changedJSON, err := serialization.NewJSONEnvelopeSerializer(registry).Serialize(event.ChangedValueObjects)
	if err != nil {
		return nil, fmt.Errorf("kafka: serialize changed value objects: %w", err)
	}

	return &Envelope{
		AggregateID:             event.AggregateID,
		Version:                 event.Ver,
		CorrelationToken:        event.Command.CorrToken,
		BoundedContext:          event.BoundedContextName,
		ContextName:             event.ContextName,
		CommandName:             event.Command.CmdName,
		SubjectName:             event.Command.SubjName,
		CommandVersion:          event.Command.Ver,
		ChangedValueObjectsJSON: string(changedJSON),
		MsVersion:               event.MsVersion,
		Result:                  resultName,
		Reason:                  event.ResultReason,
		CreatedAt:               time.Now().UTC(),
	}, nil
}

// FromEnvelope reconstructs a domain event with typed ChangedValueObjects.
// Both the v1 array envelope and explicitly registered legacy aliases are
// accepted by the shared seedworks serializer.
func FromEnvelope(envelope *Envelope, registry *serialization.Registry) (*events.DomainEvent, error) {
	if envelope == nil {
		return nil, errors.New("kafka: deserialize domain event: envelope is nil")
	}
	status, err := parseKafkaResultStatus(envelope.Result)
	if err != nil {
		return nil, err
	}
	changed, err := serialization.NewJSONEnvelopeSerializer(registry).DeserializeWithLegacy(
		[]byte(envelope.ChangedValueObjectsJSON),
	)
	if err != nil {
		if registry == nil && errors.Is(err, serialization.ErrUnknownAlias) {
			return nil, fmt.Errorf("kafka: deserialize changed value objects: %w: %v", ErrValueObjectRegistryRequired, err)
		}
		return nil, fmt.Errorf("kafka: deserialize changed value objects: %w", err)
	}
	contextName := envelope.ContextName
	if contextName == "" {
		// Envelopes written before ContextName was added used BoundedContext for
		// both fields. Preserve their read compatibility without losing new data.
		contextName = envelope.BoundedContext
	}

	return &events.DomainEvent{
		AggregateID:         envelope.AggregateID,
		Ver:                 envelope.Version,
		Command:             events.NewCommandToAggregate(envelope.CorrelationToken, envelope.CommandName, envelope.SubjectName, envelope.CommandVersion),
		ChangedValueObjects: changed,
		BoundedContextName:  envelope.BoundedContext,
		ContextName:         contextName,
		MsVersion:           envelope.MsVersion,
		ResultStatus:        status,
		ResultReason:        envelope.Reason,
	}, nil
}

// Serialize сериализует доменное событие без changed value objects в JSON.
// Use SerializeWithRegistry for typed ChangedValueObjects.
func Serialize(event *events.DomainEvent) ([]byte, error) {
	return SerializeWithRegistry(event, nil)
}

// SerializeWithRegistry serializes a complete domain-event envelope.
func SerializeWithRegistry(event *events.DomainEvent, registry *serialization.Registry) ([]byte, error) {
	envelope, err := ToEnvelopeWithRegistry(event, registry)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(envelope)
	if err != nil {
		return nil, fmt.Errorf("kafka: serialize domain event envelope: %w", err)
	}
	return data, nil
}

// Deserialize десериализует JSON в Envelope. FromEnvelope performs the typed
// ChangedValueObjects and result-status conversion before handler dispatch.
func Deserialize(data []byte) (*Envelope, error) {
	var envelope Envelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, fmt.Errorf("deserialize domain event envelope: %w", err)
	}
	return &envelope, nil
}

func formatKafkaResultStatus(status result.DomainOperationResult) (string, error) {
	switch status {
	case result.Success, result.WithWarnings, result.Exception:
		return status.String(), nil
	default:
		return "", fmt.Errorf("%w: %d", ErrInvalidResultStatus, status)
	}
}

func parseKafkaResultStatus(value string) (result.DomainOperationResult, error) {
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
