package kafka

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/serialization"
	"github.com/google/uuid"
)

type kafkaSerializerTestVO struct {
	Text   string `json:"text"`
	Number int64  `json:"number"`
}

func newKafkaSerializerTestRegistry(t *testing.T) *serialization.Registry {
	t.Helper()
	registry := serialization.NewRegistry()
	if err := registry.Register("test.kafka.profile", func() any { return &kafkaSerializerTestVO{} }); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	return registry
}

func newKafkaSerializerTestEvent(status result.DomainOperationResult) *events.DomainEvent {
	return &events.DomainEvent{
		AggregateID: uuid.MustParse("21000000-0000-0000-0000-000000000001"),
		Ver:         41,
		Command: &events.CommandToAggregateData{
			CorrToken: uuid.MustParse("22000000-0000-0000-0000-000000000002"),
			Ver:       1042,
			CmdName:   "ИзменитьПрофиль",
			SubjName:  "user-😀",
		},
		ChangedValueObjects: map[string]any{
			"Profile": &kafkaSerializerTestVO{
				Text:   "Žluťoučký Привет 中文 😀",
				Number: 9223372036854775807,
			},
		},
		BoundedContextName: "Chat.Bounded",
		ContextName:        "Chat",
		MsVersion:          17,
		ResultStatus:       status,
		ResultReason:       "предупреждение ⚠️",
	}
}

func TestKafkaEnvelopeRoundTripPreservesCompleteEvent(t *testing.T) {
	registry := newKafkaSerializerTestRegistry(t)
	for _, status := range []result.DomainOperationResult{result.Success, result.WithWarnings, result.Exception} {
		t.Run(status.String(), func(t *testing.T) {
			original := newKafkaSerializerTestEvent(status)
			if original.Ver == original.Command.Ver {
				t.Fatal("fixture must distinguish acted-on and command versions")
			}

			data, err := SerializeWithRegistry(original, registry)
			if err != nil {
				t.Fatalf("SerializeWithRegistry() error = %v", err)
			}
			envelope, err := Deserialize(data)
			if err != nil {
				t.Fatalf("Deserialize() error = %v", err)
			}
			if envelope.Version != original.Ver || envelope.CommandVersion != original.Command.Ver {
				t.Errorf("versions = (%d, %d), want (%d, %d)", envelope.Version, envelope.CommandVersion, original.Ver, original.Command.Ver)
			}
			if envelope.BoundedContext != original.BoundedContextName || envelope.ContextName != original.ContextName {
				t.Errorf("contexts = (%q, %q), want (%q, %q)", envelope.BoundedContext, envelope.ContextName, original.BoundedContextName, original.ContextName)
			}
			if envelope.MsVersion != original.MsVersion || envelope.Result != status.String() || envelope.Reason != original.ResultReason {
				t.Errorf("result metadata = MsVersion %d Result %q Reason %q", envelope.MsVersion, envelope.Result, envelope.Reason)
			}
			if envelope.CreatedAt.IsZero() {
				t.Error("CreatedAt is zero")
			}
			wantVOJSON := `[{"key":"Profile","type":"test.kafka.profile","payload":{"text":"Žluťoučký Привет 中文 😀","number":9223372036854775807}}]`
			if envelope.ChangedValueObjectsJSON != wantVOJSON {
				t.Errorf("ChangedValueObjectsJSON = %s, want %s", envelope.ChangedValueObjectsJSON, wantVOJSON)
			}

			decoded, err := FromEnvelope(envelope, registry)
			if err != nil {
				t.Fatalf("FromEnvelope() error = %v", err)
			}
			if !reflect.DeepEqual(decoded, original) {
				t.Errorf("round trip =\n%#v\nwant\n%#v", decoded, original)
			}
			if _, ok := decoded.ChangedValueObjects["Profile"].(*kafkaSerializerTestVO); !ok {
				t.Errorf("ChangedValueObjects Profile type = %T, want *kafkaSerializerTestVO", decoded.ChangedValueObjects["Profile"])
			}
		})
	}
}

func TestKafkaEnvelopeCompatibilityHelpersSupportEmptyChanges(t *testing.T) {
	for _, changed := range []map[string]any{nil, {}} {
		original := newKafkaSerializerTestEvent(result.Success)
		original.ChangedValueObjects = changed
		data, err := Serialize(original)
		if err != nil {
			t.Fatalf("Serialize() error = %v", err)
		}
		envelope, err := Deserialize(data)
		if err != nil {
			t.Fatalf("Deserialize() error = %v", err)
		}
		if envelope.ChangedValueObjectsJSON != "[]" {
			t.Errorf("ChangedValueObjectsJSON = %q, want []", envelope.ChangedValueObjectsJSON)
		}
		decoded, err := FromEnvelope(envelope, nil)
		if err != nil {
			t.Fatalf("FromEnvelope() error = %v", err)
		}
		if decoded.ChangedValueObjects == nil || len(decoded.ChangedValueObjects) != 0 {
			t.Errorf("ChangedValueObjects = %#v, want non-nil empty map", decoded.ChangedValueObjects)
		}
	}
}

func TestKafkaEnvelopeRequiresRegistryForTypedChanges(t *testing.T) {
	original := newKafkaSerializerTestEvent(result.Success)
	if _, err := Serialize(original); !errors.Is(err, ErrValueObjectRegistryRequired) {
		t.Fatalf("Serialize() error = %v, want ErrValueObjectRegistryRequired", err)
	}
	envelope, err := ToEnvelopeWithRegistry(original, newKafkaSerializerTestRegistry(t))
	if err != nil {
		t.Fatalf("ToEnvelopeWithRegistry() error = %v", err)
	}
	if _, err := FromEnvelope(envelope, nil); !errors.Is(err, ErrValueObjectRegistryRequired) {
		t.Fatalf("FromEnvelope() error = %v, want ErrValueObjectRegistryRequired", err)
	}
}

func TestKafkaEnvelopeRejectsInvalidInput(t *testing.T) {
	if _, err := ToEnvelope(nil); err == nil {
		t.Fatal("ToEnvelope(nil) error = nil")
	}
	withoutCommand := newKafkaSerializerTestEvent(result.Success)
	withoutCommand.Command = nil
	withoutCommand.ChangedValueObjects = nil
	if _, err := ToEnvelope(withoutCommand); err == nil {
		t.Fatal("ToEnvelope() with nil command error = nil")
	}
	if _, err := FromEnvelope(nil, nil); err == nil {
		t.Fatal("FromEnvelope(nil) error = nil")
	}
	if _, err := Deserialize([]byte(`{"aggregateId":`)); err == nil {
		t.Fatal("Deserialize(malformed JSON) error = nil")
	}

	for _, status := range []string{"", "Unknown", "success", "0"} {
		envelope := &Envelope{ChangedValueObjectsJSON: "[]", Result: status}
		if _, err := FromEnvelope(envelope, nil); !errors.Is(err, ErrInvalidResultStatus) {
			t.Errorf("FromEnvelope(Result=%q) error = %v, want ErrInvalidResultStatus", status, err)
		}
	}
	invalid := newKafkaSerializerTestEvent(result.DomainOperationResult(99))
	invalid.ChangedValueObjects = nil
	if _, err := ToEnvelope(invalid); !errors.Is(err, ErrInvalidResultStatus) {
		t.Fatalf("ToEnvelope(invalid result) error = %v, want ErrInvalidResultStatus", err)
	}
}

func TestKafkaEnvelopeReadsExplicitLegacyAlias(t *testing.T) {
	registry := newKafkaSerializerTestRegistry(t)
	const legacyAlias = "ProfileVO, LegacyAssembly, Version=1.0.0.0"
	if err := registry.RegisterLegacyAlias("test.kafka.profile", legacyAlias); err != nil {
		t.Fatalf("RegisterLegacyAlias() error = %v", err)
	}
	envelope := &Envelope{
		ChangedValueObjectsJSON: `{"Profile":{"$type":"` + legacyAlias + `","value":{"text":"legacy Привет 😀","number":42}}}`,
		Result:                  result.WithWarnings.String(),
	}
	decoded, err := FromEnvelope(envelope, registry)
	if err != nil {
		t.Fatalf("FromEnvelope() error = %v", err)
	}
	profile, ok := decoded.ChangedValueObjects["Profile"].(*kafkaSerializerTestVO)
	if !ok || profile.Text != "legacy Привет 😀" || profile.Number != 42 {
		t.Fatalf("decoded Profile = %#v (%T)", decoded.ChangedValueObjects["Profile"], decoded.ChangedValueObjects["Profile"])
	}
	reencoded, err := ToEnvelopeWithRegistry(decoded, registry)
	if err != nil {
		t.Fatalf("ToEnvelopeWithRegistry() error = %v", err)
	}
	if strings.Contains(reencoded.ChangedValueObjectsJSON, legacyAlias) || !strings.Contains(reencoded.ChangedValueObjectsJSON, `"type":"test.kafka.profile"`) {
		t.Errorf("re-encoded VO JSON does not use canonical alias: %s", reencoded.ChangedValueObjectsJSON)
	}
}
