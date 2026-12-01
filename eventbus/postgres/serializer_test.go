package postgres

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

const (
	testVOAlias       = "test.profile"
	testVOLegacyAlias = "ProfileVO, LegacyAssembly, Version=1.0.0.0, Culture=neutral, PublicKeyToken=null"
)

type serializerTestVO struct {
	Text   string `json:"text"`
	Number int64  `json:"number"`
}

func newSerializerTestRegistry(t *testing.T) *serialization.Registry {
	t.Helper()
	registry := serialization.NewRegistry()
	if err := registry.Register(testVOAlias, func() any { return &serializerTestVO{} }); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	return registry
}

func newSerializerTestEvent(status result.DomainOperationResult) *events.DomainEvent {
	return &events.DomainEvent{
		AggregateID: uuid.MustParse("10000000-0000-0000-0000-000000000001"),
		Ver:         41,
		Command: &events.CommandToAggregateData{
			CorrToken: uuid.MustParse("20000000-0000-0000-0000-000000000002"),
			Ver:       1042,
			CmdName:   "ИзменитьПрофиль",
			SubjName:  "user-😀",
		},
		ChangedValueObjects: map[string]any{
			"Profile": &serializerTestVO{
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

func TestDomainEventSerializerRoundTripPreservesAllFields(t *testing.T) {
	registry := newSerializerTestRegistry(t)
	serializer := NewDomainEventSerializer(Options{ValueObjectRegistry: registry})

	for _, status := range []result.DomainOperationResult{result.Success, result.WithWarnings, result.Exception} {
		t.Run(status.String(), func(t *testing.T) {
			original := newSerializerTestEvent(status)
			if original.Ver == original.Command.Ver {
				t.Fatal("test fixture must distinguish acted-on and resulting versions")
			}

			envelope, err := serializer.ToEnvelope(original)
			if err != nil {
				t.Fatalf("ToEnvelope() error = %v", err)
			}
			if envelope.AggregateID != original.AggregateID {
				t.Errorf("AggregateID = %v, want %v", envelope.AggregateID, original.AggregateID)
			}
			if envelope.Version != original.Ver {
				t.Errorf("Version = %d, want acted-on %d", envelope.Version, original.Ver)
			}
			if envelope.CommandVersion != original.Command.Ver {
				t.Errorf("CommandVersion = %d, want resulting %d", envelope.CommandVersion, original.Command.Ver)
			}
			if envelope.CorrelationToken != original.Command.CorrToken ||
				envelope.CommandName != original.Command.CmdName ||
				envelope.SubjectName != original.Command.SubjName {
				t.Errorf("command metadata = %#v, want %#v", envelope, original.Command)
			}
			if envelope.BoundedContext != original.BoundedContextName {
				t.Errorf("BoundedContext = %q, want %q", envelope.BoundedContext, original.BoundedContextName)
			}
			if envelope.ContextName != original.ContextName {
				t.Errorf("ContextName = %q, want %q", envelope.ContextName, original.ContextName)
			}
			if envelope.MsVersion != original.MsVersion {
				t.Errorf("MsVersion = %d, want %d", envelope.MsVersion, original.MsVersion)
			}
			if envelope.Result != status.String() {
				t.Errorf("Result = %q, want %q", envelope.Result, status.String())
			}
			if envelope.Reason != original.ResultReason {
				t.Errorf("Reason = %q, want %q", envelope.Reason, original.ResultReason)
			}
			if envelope.CreatedAt.IsZero() {
				t.Error("CreatedAt is zero")
			}
			wantVOJSON := `[{"key":"Profile","type":"test.profile","payload":{"text":"Žluťoučký Привет 中文 😀","number":9223372036854775807}}]`
			if envelope.ChangedValueObjectsJSON != wantVOJSON {
				t.Errorf("ChangedValueObjectsJSON = %s, want %s", envelope.ChangedValueObjectsJSON, wantVOJSON)
			}

			decoded, err := serializer.FromEnvelope(envelope)
			if err != nil {
				t.Fatalf("FromEnvelope() error = %v", err)
			}
			if decoded.Ver != original.Ver || decoded.Command.Ver != original.Command.Ver {
				t.Errorf("decoded versions = (%d, %d), want acted-on/resulting (%d, %d)",
					decoded.Ver, decoded.Command.Ver, original.Ver, original.Command.Ver)
			}
			if decoded.ResultStatus != status {
				t.Errorf("decoded ResultStatus = %v, want %v", decoded.ResultStatus, status)
			}
			if !reflect.DeepEqual(decoded, original) {
				t.Errorf("round trip = %#v, want %#v", decoded, original)
			}
		})
	}
}

func TestDomainEventSerializerEmptyValueObjectsNeedNoRegistrations(t *testing.T) {
	for _, test := range []struct {
		name    string
		changed map[string]any
	}{
		{name: "nil map", changed: nil},
		{name: "empty map", changed: map[string]any{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			original := newSerializerTestEvent(result.Success)
			original.ChangedValueObjects = test.changed

			envelope, err := ToEnvelope(original)
			if err != nil {
				t.Fatalf("ToEnvelope() error = %v", err)
			}
			if envelope.ChangedValueObjectsJSON != "[]" {
				t.Fatalf("ChangedValueObjectsJSON = %q, want []", envelope.ChangedValueObjectsJSON)
			}
			decoded, err := FromEnvelope(envelope, nil)
			if err != nil {
				t.Fatalf("FromEnvelope() error = %v", err)
			}
			if decoded.ChangedValueObjects == nil || len(decoded.ChangedValueObjects) != 0 {
				t.Fatalf("decoded ChangedValueObjects = %#v, want non-nil empty map", decoded.ChangedValueObjects)
			}
		})
	}

	serializer := NewDomainEventSerializer(Options{ValueObjectRegistry: serialization.NewRegistry()})
	original := newSerializerTestEvent(result.Success)
	original.ChangedValueObjects = map[string]any{}
	if _, err := serializer.ToEnvelope(original); err != nil {
		t.Fatalf("ToEnvelope() with empty registry error = %v", err)
	}
}

func TestDomainEventSerializerNullAndEmptyValueObjectJSON(t *testing.T) {
	for _, payload := range []string{"null", "[]", "{}"} {
		t.Run(payload, func(t *testing.T) {
			envelope := &Envelope{
				ChangedValueObjectsJSON: payload,
				Result:                  result.Exception.String(),
			}
			decoded, err := FromEnvelope(envelope, nil)
			if err != nil {
				t.Fatalf("FromEnvelope(%s) error = %v", payload, err)
			}
			if decoded.ChangedValueObjects == nil || len(decoded.ChangedValueObjects) != 0 {
				t.Errorf("ChangedValueObjects = %#v, want non-nil empty map", decoded.ChangedValueObjects)
			}
			if decoded.ResultStatus != result.Exception {
				t.Errorf("ResultStatus = %v, want Exception", decoded.ResultStatus)
			}
		})
	}
}

func TestDomainEventSerializerRequiresRegistryForNonEmptyValueObjects(t *testing.T) {
	original := newSerializerTestEvent(result.Success)
	for _, test := range []struct {
		name string
		call func() error
	}{
		{
			name: "compatibility ToEnvelope",
			call: func() error {
				_, err := ToEnvelope(original)
				return err
			},
		},
		{
			name: "explicit nil registry",
			call: func() error {
				_, err := ToEnvelopeWithRegistry(original, nil)
				return err
			},
		},
		{
			name: "options without registry",
			call: func() error {
				_, err := NewDomainEventSerializer(Options{}).ToEnvelope(original)
				return err
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := test.call(); !errors.Is(err, ErrValueObjectRegistryRequired) {
				t.Fatalf("error = %v, want ErrValueObjectRegistryRequired", err)
			}
		})
	}

	envelope, err := ToEnvelopeWithRegistry(original, newSerializerTestRegistry(t))
	if err != nil {
		t.Fatalf("ToEnvelopeWithRegistry() error = %v", err)
	}
	if _, err := FromEnvelope(envelope, nil); !errors.Is(err, ErrValueObjectRegistryRequired) {
		t.Fatalf("FromEnvelope() error = %v, want ErrValueObjectRegistryRequired", err)
	}
}

func TestDomainEventSerializerRejectsUnregisteredType(t *testing.T) {
	for _, test := range []struct {
		name  string
		value any
	}{
		{name: "unregistered concrete type", value: &serializerTestVO{}},
		{name: "nil value", value: nil},
		{name: "typed nil value", value: (*serializerTestVO)(nil)},
	} {
		t.Run(test.name, func(t *testing.T) {
			original := newSerializerTestEvent(result.Success)
			original.ChangedValueObjects = map[string]any{"Profile": test.value}
			_, err := ToEnvelopeWithRegistry(original, serialization.NewRegistry())
			if !errors.Is(err, serialization.ErrUnregisteredType) {
				t.Fatalf("ToEnvelopeWithRegistry() error = %v, want ErrUnregisteredType", err)
			}
		})
	}
}

func TestDomainEventSerializerRejectsInvalidValueObjectJSON(t *testing.T) {
	registry := newSerializerTestRegistry(t)
	for _, test := range []struct {
		name    string
		payload string
		want    error
	}{
		{name: "unknown alias", payload: `[{"key":"Profile","type":"unknown","payload":{"text":"x","number":1}}]`, want: serialization.ErrUnknownAlias},
		{name: "malformed JSON", payload: `[`, want: serialization.ErrInvalidPayload},
		{name: "trailing input", payload: `[] true`, want: serialization.ErrInvalidPayload},
		{name: "null item payload", payload: `[{"key":"Profile","type":"test.profile","payload":null}]`, want: serialization.ErrInvalidPayload},
		{name: "malformed typed payload", payload: `[{"key":"Profile","type":"test.profile","payload":{"text":42,"number":1}}]`},
		{name: "legacy trailing input", payload: `{} false`, want: serialization.ErrInvalidPayload},
	} {
		t.Run(test.name, func(t *testing.T) {
			envelope := &Envelope{ChangedValueObjectsJSON: test.payload, Result: result.Success.String()}
			decoded, err := FromEnvelope(envelope, registry)
			if err == nil {
				t.Fatalf("FromEnvelope() = %#v, nil error; want failure", decoded)
			}
			if test.want != nil && !errors.Is(err, test.want) {
				t.Fatalf("FromEnvelope() error = %v, want %v", err, test.want)
			}
		})
	}
}

func TestDomainEventSerializerReadsExplicitLegacyAlias(t *testing.T) {
	registry := newSerializerTestRegistry(t)
	if err := registry.RegisterLegacyAlias(testVOAlias, testVOLegacyAlias); err != nil {
		t.Fatalf("RegisterLegacyAlias() error = %v", err)
	}
	envelope := &Envelope{
		AggregateID:             uuid.MustParse("10000000-0000-0000-0000-000000000001"),
		Version:                 41,
		CommandVersion:          1042,
		ChangedValueObjectsJSON: `{"Profile":{"$type":"` + testVOLegacyAlias + `","value":{"text":"legacy Привет 😀","number":9223372036854775806}}}`,
		Result:                  result.WithWarnings.String(),
	}

	decoded, err := FromEnvelope(envelope, registry)
	if err != nil {
		t.Fatalf("FromEnvelope() error = %v", err)
	}
	profile, ok := decoded.ChangedValueObjects["Profile"].(*serializerTestVO)
	if !ok {
		t.Fatalf("decoded VO type = %T, want *serializerTestVO", decoded.ChangedValueObjects["Profile"])
	}
	if profile.Text != "legacy Привет 😀" || profile.Number != 9223372036854775806 {
		t.Fatalf("decoded VO = %#v", profile)
	}
	if decoded.ResultStatus != result.WithWarnings {
		t.Fatalf("ResultStatus = %v, want WithWarnings", decoded.ResultStatus)
	}

	reencoded, err := ToEnvelopeWithRegistry(decoded, registry)
	if err != nil {
		t.Fatalf("ToEnvelopeWithRegistry() error = %v", err)
	}
	if strings.Contains(reencoded.ChangedValueObjectsJSON, testVOLegacyAlias) {
		t.Fatalf("re-encoded VO JSON contains legacy alias: %s", reencoded.ChangedValueObjectsJSON)
	}
	if !strings.Contains(reencoded.ChangedValueObjectsJSON, `"type":"test.profile"`) {
		t.Fatalf("re-encoded VO JSON lacks canonical alias: %s", reencoded.ChangedValueObjectsJSON)
	}
}

func TestDomainEventSerializerRejectsInvalidInputs(t *testing.T) {
	if _, err := ToEnvelope(nil); err == nil {
		t.Fatal("ToEnvelope(nil) error = nil")
	}
	withoutCommand := newSerializerTestEvent(result.Success)
	withoutCommand.Command = nil
	withoutCommand.ChangedValueObjects = nil
	if _, err := ToEnvelope(withoutCommand); err == nil {
		t.Fatal("ToEnvelope() with nil command error = nil")
	}
	if _, err := FromEnvelope(nil, nil); err == nil {
		t.Fatal("FromEnvelope(nil) error = nil")
	}

	for _, status := range []string{"", "Unknown", "success", "0"} {
		envelope := &Envelope{ChangedValueObjectsJSON: "[]", Result: status}
		decoded, err := FromEnvelope(envelope, nil)
		if !errors.Is(err, ErrInvalidResultStatus) {
			t.Errorf("FromEnvelope(Result=%q) error = %v, want ErrInvalidResultStatus", status, err)
		}
		if decoded != nil {
			t.Errorf("FromEnvelope(Result=%q) event = %#v, want nil", status, decoded)
		}
	}

	invalid := newSerializerTestEvent(result.DomainOperationResult(99))
	invalid.ChangedValueObjects = nil
	if _, err := ToEnvelope(invalid); !errors.Is(err, ErrInvalidResultStatus) {
		t.Fatalf("ToEnvelope(invalid result) error = %v, want ErrInvalidResultStatus", err)
	}
}
