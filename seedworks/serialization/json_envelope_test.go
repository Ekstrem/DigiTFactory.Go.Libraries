package serialization

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

const netV1EnvelopeFixture = `[{"key":"Name","type":"str","payload":{"value":"\u041F\u0440\u0438\u0432\u0435\u0442 \uD83D\uDE00"}},{"key":"Count","type":"int64","payload":{"value":9223372036854775806}},{"key":"Flag","type":"bool","payload":{"value":true}}]`

const netLegacyEnvelopeFixture = `{"Name":{"$type":"StringVo, NetVoGolden, Version=1.0.0.0, Culture=neutral, PublicKeyToken=null","value":{"value":"\u041F\u0440\u0438\u0432\u0435\u0442 \uD83D\uDE00"}},"Count":{"$type":"Int64Vo, NetVoGolden, Version=1.0.0.0, Culture=neutral, PublicKeyToken=null","value":{"value":9223372036854775806}},"Flag":{"$type":"BoolVo, NetVoGolden, Version=1.0.0.0, Culture=neutral, PublicKeyToken=null","value":{"value":true}}}`

const (
	netStringLegacyName = "StringVo, NetVoGolden, Version=1.0.0.0, Culture=neutral, PublicKeyToken=null"
	netInt64LegacyName  = "Int64Vo, NetVoGolden, Version=1.0.0.0, Culture=neutral, PublicKeyToken=null"
	netBoolLegacyName   = "BoolVo, NetVoGolden, Version=1.0.0.0, Culture=neutral, PublicKeyToken=null"
)

type profileVO struct {
	DisplayName string `json:"displayName"`
	Quota       int64  `json:"quota"`
}

type goldenStringVO struct {
	Value string `json:"value"`
}

type goldenInt64VO struct {
	Value int64 `json:"value"`
}

type goldenBoolVO struct {
	Value bool `json:"value"`
}

func newProfileSerializer(t *testing.T) *JSONEnvelopeSerializer {
	t.Helper()
	registry := NewRegistry()
	if err := registry.Register("test.profile", func() any { return &profileVO{} }); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	return NewJSONEnvelopeSerializer(registry)
}

func newGoldenSerializer(t *testing.T) *JSONEnvelopeSerializer {
	t.Helper()
	registry := NewRegistry()
	registrations := []struct {
		alias   string
		legacy  string
		factory Factory
	}{
		{alias: "str", legacy: netStringLegacyName, factory: func() any { return &goldenStringVO{} }},
		{alias: "int64", legacy: netInt64LegacyName, factory: func() any { return &goldenInt64VO{} }},
		{alias: "bool", legacy: netBoolLegacyName, factory: func() any { return &goldenBoolVO{} }},
	}
	for _, registration := range registrations {
		if err := registry.Register(registration.alias, registration.factory); err != nil {
			t.Fatalf("Register(%q) error = %v", registration.alias, err)
		}
		if err := registry.RegisterLegacyAlias(registration.alias, registration.legacy); err != nil {
			t.Fatalf("RegisterLegacyAlias(%q) error = %v", registration.alias, err)
		}
	}
	return NewJSONEnvelopeSerializer(registry)
}

func assertGoldenValues(t *testing.T, values map[string]any) {
	t.Helper()
	if len(values) != 3 {
		t.Fatalf("decoded length = %d, want 3", len(values))
	}
	name, ok := values["Name"].(*goldenStringVO)
	if !ok {
		t.Fatalf("Name type = %T, want *goldenStringVO", values["Name"])
	}
	if name.Value != "Привет 😀" {
		t.Fatalf("Name.Value = %q, want %q", name.Value, "Привет 😀")
	}
	count, ok := values["Count"].(*goldenInt64VO)
	if !ok {
		t.Fatalf("Count type = %T, want *goldenInt64VO", values["Count"])
	}
	if count.Value != 9223372036854775806 {
		t.Fatalf("Count.Value = %d, want 9223372036854775806", count.Value)
	}
	flag, ok := values["Flag"].(*goldenBoolVO)
	if !ok {
		t.Fatalf("Flag type = %T, want *goldenBoolVO", values["Flag"])
	}
	if !flag.Value {
		t.Fatal("Flag.Value = false, want true")
	}
}

func TestJSONEnvelopeV1FixtureAndDeterministicKeyOrder(t *testing.T) {
	serializer := newProfileSerializer(t)
	values := map[string]any{
		"z-last":  &profileVO{DisplayName: "第二", Quota: -9223372036854775807},
		"a-first": &profileVO{DisplayName: "Алиса 😀", Quota: 9223372036854775807},
	}
	want := `[{"key":"a-first","type":"test.profile","payload":{"displayName":"Алиса 😀","quota":9223372036854775807}},{"key":"z-last","type":"test.profile","payload":{"displayName":"第二","quota":-9223372036854775807}}]`
	for iteration := range 20 {
		data, err := serializer.Serialize(values)
		if err != nil {
			t.Fatalf("Serialize() iteration %d error = %v", iteration, err)
		}
		if string(data) != want {
			t.Fatalf("Serialize() = %s, want %s", data, want)
		}
	}
}

func TestJSONEnvelopeEmptyMapUsesEmptyArray(t *testing.T) {
	serializer := newProfileSerializer(t)
	for _, values := range []map[string]any{{}, nil} {
		data, err := serializer.Serialize(values)
		if err != nil {
			t.Fatalf("Serialize() error = %v", err)
		}
		if string(data) != "[]" {
			t.Fatalf("Serialize() = %s, want []", data)
		}
	}
}

func TestJSONEnvelopeRoundTripPreservesUnicodeAndInt64(t *testing.T) {
	serializer := newProfileSerializer(t)
	original := map[string]any{
		"документ-😀": &profileVO{DisplayName: "Žluťoučký 中文 😀", Quota: 9007199254740993},
	}
	data, err := serializer.Serialize(original)
	if err != nil {
		t.Fatalf("Serialize() error = %v", err)
	}
	decoded, err := serializer.Deserialize(data)
	if err != nil {
		t.Fatalf("Deserialize() error = %v", err)
	}
	if !reflect.DeepEqual(decoded, original) {
		t.Fatalf("round trip = %#v, want %#v", decoded, original)
	}
}

func TestJSONEnvelopeDeserializeV1Fixture(t *testing.T) {
	serializer := newProfileSerializer(t)
	fixture := `[{"key":"профиль","type":"test.profile","payload":{"displayName":"\u0410\u043b\u0438\u0441\u0430 \uD83D\uDE00","quota":9223372036854775807}}]`
	decoded, err := serializer.Deserialize([]byte(fixture))
	if err != nil {
		t.Fatalf("Deserialize() error = %v", err)
	}
	profile, ok := decoded["профиль"].(*profileVO)
	if !ok {
		t.Fatalf("decoded type = %T, want *profileVO", decoded["профиль"])
	}
	if profile.DisplayName != "Алиса 😀" || profile.Quota != 9223372036854775807 {
		t.Fatalf("decoded profile = %#v", profile)
	}
}

func TestJSONEnvelopeSerializeRejectsUnregisteredType(t *testing.T) {
	serializer := NewJSONEnvelopeSerializer(NewRegistry())
	_, err := serializer.Serialize(map[string]any{"key": &profileVO{}})
	if !errors.Is(err, ErrUnregisteredType) {
		t.Fatalf("Serialize() error = %v, want ErrUnregisteredType", err)
	}
}

func TestJSONEnvelopeSerializeRejectsNilValues(t *testing.T) {
	serializer := newProfileSerializer(t)
	for _, value := range []any{nil, (*profileVO)(nil)} {
		if _, err := serializer.Serialize(map[string]any{"key": value}); !errors.Is(err, ErrUnregisteredType) {
			t.Fatalf("Serialize(%T) error = %v, want ErrUnregisteredType", value, err)
		}
	}
}

func TestJSONEnvelopeDeserializeRejectsUnknownAlias(t *testing.T) {
	serializer := newProfileSerializer(t)
	_, err := serializer.Deserialize([]byte(`[{"key":"key","type":"not.registered","payload":{"displayName":"x","quota":1}}]`))
	if !errors.Is(err, ErrUnknownAlias) {
		t.Fatalf("Deserialize() error = %v, want ErrUnknownAlias", err)
	}
}

func TestJSONEnvelopeDeserializeRejectsMalformedPayload(t *testing.T) {
	serializer := newProfileSerializer(t)
	tests := []struct {
		name    string
		payload string
	}{
		{name: "invalid JSON", payload: `[`},
		{name: "wrong top level", payload: `{}`},
		{name: "trailing JSON", payload: `[] true`},
		{name: "missing discriminator", payload: `[{"key":"key","payload":{"displayName":"x","quota":1}}]`},
		{name: "null discriminator", payload: `[{"key":"key","type":null,"payload":{"displayName":"x","quota":1}}]`},
		{name: "missing payload", payload: `[{"key":"key","type":"test.profile"}]`},
		{name: "null payload", payload: `[{"key":"key","type":"test.profile","payload":null}]`},
		{name: "wrong payload shape", payload: `[{"key":"key","type":"test.profile","payload":[]}]`},
		{name: "wrong payload field type", payload: `[{"key":"key","type":"test.profile","payload":{"displayName":42,"quota":1}}]`},
		{name: "int64 overflow", payload: `[{"key":"key","type":"test.profile","payload":{"displayName":"x","quota":9223372036854775808}}]`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := serializer.Deserialize([]byte(test.payload)); err == nil {
				t.Fatalf("Deserialize(%s) error = nil, want error", test.payload)
			}
		})
	}
}

func TestJSONEnvelopeFactoryMustReturnRegisteredType(t *testing.T) {
	registry := NewRegistry()
	calls := 0
	if err := registry.Register("changing", func() any {
		calls++
		if calls == 1 {
			return &profileVO{}
		}
		return &goldenStringVO{}
	}); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	serializer := NewJSONEnvelopeSerializer(registry)
	_, err := serializer.Deserialize([]byte(`[{"key":"key","type":"changing","payload":{"value":"x"}}]`))
	if !errors.Is(err, ErrInvalidFactory) {
		t.Fatalf("Deserialize() error = %v, want ErrInvalidFactory", err)
	}
}

func TestJSONEnvelopeNullInputProducesEmptyMap(t *testing.T) {
	serializer := newProfileSerializer(t)
	decoded, err := serializer.Deserialize([]byte(`null`))
	if err != nil {
		t.Fatalf("Deserialize() error = %v", err)
	}
	if decoded == nil || len(decoded) != 0 {
		t.Fatalf("Deserialize(null) = %#v, want non-nil empty map", decoded)
	}
}

func TestJSONEnvelopeDuplicateKeysUseLastValue(t *testing.T) {
	serializer := newProfileSerializer(t)
	fixture := `[{"key":"same","type":"test.profile","payload":{"displayName":"first","quota":1}},{"key":"same","type":"test.profile","payload":{"displayName":"last","quota":2}}]`
	decoded, err := serializer.Deserialize([]byte(fixture))
	if err != nil {
		t.Fatalf("Deserialize() error = %v", err)
	}
	profile := decoded["same"].(*profileVO)
	if profile.DisplayName != "last" || profile.Quota != 2 {
		t.Fatalf("decoded duplicate = %#v, want last value", profile)
	}
}

func TestDeserializeNetV1GoldenAndSemanticReencode(t *testing.T) {
	serializer := newGoldenSerializer(t)
	decoded, err := serializer.Deserialize([]byte(netV1EnvelopeFixture))
	if err != nil {
		t.Fatalf("Deserialize(.NET v1) error = %v", err)
	}
	assertGoldenValues(t, decoded)

	reencoded, err := serializer.Serialize(decoded)
	if err != nil {
		t.Fatalf("Serialize(.NET v1 values) error = %v", err)
	}
	want := `[{"key":"Count","type":"int64","payload":{"value":9223372036854775806}},{"key":"Flag","type":"bool","payload":{"value":true}},{"key":"Name","type":"str","payload":{"value":"Привет 😀"}}]`
	if string(reencoded) != want {
		t.Fatalf("semantic re-encode = %s, want %s", reencoded, want)
	}
	roundTripped, err := serializer.Deserialize(reencoded)
	if err != nil {
		t.Fatalf("Deserialize(re-encoded v1) error = %v", err)
	}
	assertGoldenValues(t, roundTripped)
}

func TestDeserializeNetLegacyGoldenAndSemanticReencode(t *testing.T) {
	serializer := newGoldenSerializer(t)
	if _, err := serializer.Deserialize([]byte(netLegacyEnvelopeFixture)); err == nil {
		t.Fatal("Deserialize(.NET legacy) error = nil, want v1 format error")
	}
	decoded, err := serializer.DeserializeWithLegacy([]byte(netLegacyEnvelopeFixture))
	if err != nil {
		t.Fatalf("DeserializeWithLegacy(.NET legacy) error = %v", err)
	}
	assertGoldenValues(t, decoded)

	reencoded, err := serializer.Serialize(decoded)
	if err != nil {
		t.Fatalf("Serialize(.NET legacy values) error = %v", err)
	}
	if strings.Contains(string(reencoded), "NetVoGolden") {
		t.Fatalf("re-encoded v1 contains legacy AQN: %s", reencoded)
	}
	for _, alias := range []string{`"type":"str"`, `"type":"int64"`, `"type":"bool"`} {
		if !strings.Contains(string(reencoded), alias) {
			t.Fatalf("re-encoded v1 does not contain %s: %s", alias, reencoded)
		}
	}
	roundTripped, err := serializer.DeserializeWithLegacy(reencoded)
	if err != nil {
		t.Fatalf("DeserializeWithLegacy(re-encoded v1) error = %v", err)
	}
	assertGoldenValues(t, roundTripped)
}

func TestDeserializeWithLegacyAcceptsCanonicalAlias(t *testing.T) {
	registry := NewRegistry()
	if err := registry.Register("str", func() any { return &goldenStringVO{} }); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	serializer := NewJSONEnvelopeSerializer(registry)
	fixture := `{"Name":{"$type":"str","value":{"value":"canonical"}}}`
	decoded, err := serializer.DeserializeWithLegacy([]byte(fixture))
	if err != nil {
		t.Fatalf("DeserializeWithLegacy() error = %v", err)
	}
	if got := decoded["Name"].(*goldenStringVO).Value; got != "canonical" {
		t.Fatalf("decoded value = %q, want canonical", got)
	}
}

func TestDeserializeWithLegacyRejectsUnmappedAssemblyName(t *testing.T) {
	registry := NewRegistry()
	if err := registry.Register("str", func() any { return &goldenStringVO{} }); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	serializer := NewJSONEnvelopeSerializer(registry)
	fixture := `{"Name":{"$type":"` + netStringLegacyName + `","value":{"value":"x"}}}`
	if _, err := serializer.DeserializeWithLegacy([]byte(fixture)); !errors.Is(err, ErrUnknownAlias) {
		t.Fatalf("DeserializeWithLegacy() error = %v, want ErrUnknownAlias", err)
	}
}

func TestDeserializeWithLegacyRejectsMalformedPayload(t *testing.T) {
	serializer := newGoldenSerializer(t)
	tests := []struct {
		name    string
		payload string
	}{
		{name: "invalid JSON", payload: `{`},
		{name: "wrong top level", payload: `true`},
		{name: "missing discriminator", payload: `{"Name":{"value":{"value":"x"}}}`},
		{name: "null discriminator", payload: `{"Name":{"$type":null,"value":{"value":"x"}}}`},
		{name: "non-string discriminator", payload: `{"Name":{"$type":42,"value":{"value":"x"}}}`},
		{name: "empty discriminator", payload: `{"Name":{"$type":"","value":{"value":"x"}}}`},
		{name: "missing value", payload: `{"Name":{"$type":"str"}}`},
		{name: "null value", payload: `{"Name":{"$type":"str","value":null}}`},
		{name: "wrong value shape", payload: `{"Name":{"$type":"str","value":[]}}`},
		{name: "wrong value field type", payload: `{"Count":{"$type":"int64","value":{"value":"not-a-number"}}}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := serializer.DeserializeWithLegacy([]byte(test.payload)); err == nil {
				t.Fatalf("DeserializeWithLegacy(%s) error = nil, want error", test.payload)
			}
		})
	}
}

func TestDeserializeWithLegacyEmptyInputs(t *testing.T) {
	serializer := newGoldenSerializer(t)
	for _, payload := range []string{`{}`, `null`, `[]`} {
		decoded, err := serializer.DeserializeWithLegacy([]byte(payload))
		if err != nil {
			t.Fatalf("DeserializeWithLegacy(%s) error = %v", payload, err)
		}
		if decoded == nil || len(decoded) != 0 {
			t.Fatalf("DeserializeWithLegacy(%s) = %#v, want non-nil empty map", payload, decoded)
		}
	}
}
