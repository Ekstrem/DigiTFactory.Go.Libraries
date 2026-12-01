package serialization

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
)

// ErrInvalidPayload reports malformed JSON or a JSON value that cannot be
// decoded as its explicitly registered value-object type.
var ErrInvalidPayload = errors.New("invalid value object JSON payload")

// JSONEnvelopeSerializer implements the v1 array envelope
// [{"key":"...","type":"...","payload":...}]. Payload encoding uses the
// standard library's encoding/json rules, including struct json tags.
type JSONEnvelopeSerializer struct {
	registry *Registry
}

// NewJSONEnvelopeSerializer creates a v1 serializer backed by registry. A nil
// registry creates an empty registry, which is useful when all input must be
// rejected until aliases are explicitly registered.
func NewJSONEnvelopeSerializer(registry *Registry) *JSONEnvelopeSerializer {
	if registry == nil {
		registry = NewRegistry()
	}
	return &JSONEnvelopeSerializer{registry: registry}
}

type envelope struct {
	Key     string          `json:"key"`
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// Serialize encodes valueObjects as a v1 JSON array. Entries are sorted by key
// using ordinal string order, making output deterministic. Empty and nil maps
// encode as []. Values are encoded using their concrete registered types.
func (s *JSONEnvelopeSerializer) Serialize(valueObjects map[string]any) ([]byte, error) {
	if s == nil || s.registry == nil {
		return nil, fmt.Errorf("%w: serializer has no registry", ErrInvalidPayload)
	}

	keys := make([]string, 0, len(valueObjects))
	for key := range valueObjects {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	items := make([]envelope, 0, len(keys))
	for _, key := range keys {
		value := valueObjects[key]
		alias, err := s.registry.aliasFor(value)
		if err != nil {
			return nil, fmt.Errorf("serialize value object %q: %w", key, err)
		}
		payload, err := json.Marshal(value)
		if err != nil {
			return nil, fmt.Errorf("serialize value object %q payload: %w", key, err)
		}
		if isNull(payload) {
			return nil, fmt.Errorf("serialize value object %q: %w: payload is null", key, ErrInvalidPayload)
		}
		items = append(items, envelope{Key: key, Type: alias, Payload: payload})
	}

	data, err := json.Marshal(items)
	if err != nil {
		return nil, fmt.Errorf("serialize v1 envelope: %w", err)
	}
	return data, nil
}

// Deserialize decodes only the v1 array envelope. Every discriminator must be
// explicitly registered. Null input and an empty array produce a non-nil empty
// map, matching the .NET serializer. If an array contains a duplicate key, the
// last value wins, also matching the .NET dictionary assignment behavior.
func (s *JSONEnvelopeSerializer) Deserialize(data []byte) (map[string]any, error) {
	if s == nil || s.registry == nil {
		return nil, fmt.Errorf("%w: serializer has no registry", ErrInvalidPayload)
	}

	var items []envelope
	if err := decodeSingleJSON(data, &items); err != nil {
		return nil, fmt.Errorf("deserialize v1 envelope: %w", err)
	}
	result := make(map[string]any, len(items))
	for index, item := range items {
		value, err := s.decodeValue(item.Type, item.Payload)
		if err != nil {
			return nil, fmt.Errorf("deserialize v1 item %d with key %q: %w", index, item.Key, err)
		}
		result[item.Key] = value
	}
	return result, nil
}

// DeserializeWithLegacy first tries the v1 array format. If that fails, it
// tries the legacy dictionary format
// {"key":{"$type":"alias-or-explicit-legacy-alias","value":payload}}.
// Both canonical and explicitly registered legacy aliases are accepted. If
// both formats fail, the returned error retains both causes via errors.Join.
func (s *JSONEnvelopeSerializer) DeserializeWithLegacy(data []byte) (map[string]any, error) {
	values, v1Err := s.Deserialize(data)
	if v1Err == nil {
		return values, nil
	}

	values, legacyErr := s.deserializeLegacy(data)
	if legacyErr == nil {
		return values, nil
	}
	return nil, fmt.Errorf(
		"deserialize value objects as v1 or legacy: %w",
		errors.Join(v1Err, legacyErr),
	)
}

type legacyEnvelope struct {
	Type  json.RawMessage `json:"$type"`
	Value json.RawMessage `json:"value"`
}

func (s *JSONEnvelopeSerializer) deserializeLegacy(data []byte) (map[string]any, error) {
	var items map[string]legacyEnvelope
	if err := decodeSingleJSON(data, &items); err != nil {
		return nil, fmt.Errorf("deserialize legacy dictionary: %w", err)
	}
	result := make(map[string]any, len(items))
	for key, item := range items {
		if len(item.Type) == 0 {
			return nil, fmt.Errorf("deserialize legacy key %q: %w: missing $type", key, ErrInvalidPayload)
		}
		var alias string
		if err := json.Unmarshal(item.Type, &alias); err != nil {
			return nil, fmt.Errorf("deserialize legacy key %q $type: %w", key, err)
		}
		if alias == "" {
			return nil, fmt.Errorf("deserialize legacy key %q: %w: empty $type", key, ErrInvalidPayload)
		}
		value, err := s.decodeValue(alias, item.Value)
		if err != nil {
			return nil, fmt.Errorf("deserialize legacy key %q: %w", key, err)
		}
		result[key] = value
	}
	return result, nil
}

func (s *JSONEnvelopeSerializer) decodeValue(alias string, payload json.RawMessage) (any, error) {
	if len(payload) == 0 {
		return nil, fmt.Errorf("alias %q: %w: missing payload", alias, ErrInvalidPayload)
	}
	if isNull(payload) {
		return nil, fmt.Errorf("alias %q: %w: payload is null", alias, ErrInvalidPayload)
	}

	target, result, err := s.registry.newTarget(alias)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(payload, target); err != nil {
		return nil, fmt.Errorf("alias %q payload: %w", alias, err)
	}
	value := result()
	if value == nil {
		return nil, fmt.Errorf("alias %q: %w: decoded value is nil", alias, ErrInvalidPayload)
	}
	return value, nil
}

func decodeSingleJSON(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err != nil {
			return fmt.Errorf("%w: trailing JSON: %v", ErrInvalidPayload, err)
		}
		return fmt.Errorf("%w: multiple top-level JSON values", ErrInvalidPayload)
	}
	return nil
}

func isNull(data []byte) bool {
	return bytes.Equal(bytes.TrimSpace(data), []byte("null"))
}
