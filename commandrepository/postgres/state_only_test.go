package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestStateOnlyEventAPIsReturnExplicitUnsupported(t *testing.T) {
	repo := NewStateOnlyRepository(nil, DefaultOptions(), testLogger())
	id := uuid.New()
	entry := &DomainEventEntry{
		ID:                      id,
		Version:                 2,
		ChangedValueObjectsJSON: `{"displayName":"diff only"}`,
	}

	tests := []struct {
		name string
		call func() error
	}{
		{
			name: "GetByID",
			call: func() error {
				entries, err := repo.GetByID(context.Background(), id)
				if entries != nil {
					t.Fatalf("GetByID entries = %#v, want nil", entries)
				}
				return err
			},
		},
		{
			name: "GetByIDAndVersion",
			call: func() error {
				event, err := repo.GetByIDAndVersion(context.Background(), id, 2)
				if event != nil {
					t.Fatalf("GetByIDAndVersion event = %#v, want nil", event)
				}
				return err
			},
		},
		{
			name: "GetByCorrelationToken",
			call: func() error {
				event, err := repo.GetByCorrelationToken(context.Background(), uuid.New())
				if event != nil {
					t.Fatalf("GetByCorrelationToken event = %#v, want nil", event)
				}
				return err
			},
		},
		{name: "SaveEvent", call: func() error { return repo.SaveEvent(context.Background(), entry) }},
		{name: "SaveEventNil", call: func() error { return repo.SaveEvent(context.Background(), nil) }},
		{name: "SaveSnapshot", call: func() error { return repo.SaveSnapshot(context.Background(), id, 2, `{}`) }},
		{
			name: "GetEventCount",
			call: func() error {
				count, err := repo.GetEventCount(context.Background(), id)
				if count != 0 {
					t.Fatalf("GetEventCount count = %d, want zero with unsupported error", count)
				}
				return err
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if !errors.Is(err, ErrUnsupported) {
				t.Fatalf("error = %T %v, want errors.Is(ErrUnsupported)", err, err)
			}
		})
	}

	if err := repo.SaveEvent(context.Background(), entry); !errors.Is(err, ErrFullStateRequired) {
		t.Fatalf("SaveEvent error = %v, want errors.Is(ErrFullStateRequired)", err)
	}
}

func TestStateOnlySaveStateRejectsInvalidInputBeforeDatabaseAccess(t *testing.T) {
	repo := NewStateOnlyRepository(nil, DefaultOptions(), testLogger())
	id := uuid.New()

	tests := []struct {
		name            string
		entry           *AggregateStateEntry
		expectedVersion int64
		want            error
	}{
		{name: "nil entry", entry: nil, expectedVersion: 0, want: ErrInvalidState},
		{name: "negative expected version", entry: &AggregateStateEntry{ID: id, Version: 1, AggregateJSON: `{}`}, expectedVersion: -1, want: ErrInvalidState},
		{name: "malformed JSON", entry: &AggregateStateEntry{ID: id, Version: 1, AggregateJSON: `{"name":`}, expectedVersion: 0, want: ErrInvalidState},
		{name: "multiple JSON values", entry: &AggregateStateEntry{ID: id, Version: 1, AggregateJSON: `{} {}`}, expectedVersion: 0, want: ErrInvalidState},
		{name: "array is not an aggregate object", entry: &AggregateStateEntry{ID: id, Version: 1, AggregateJSON: `[]`}, expectedVersion: 0, want: ErrInvalidState},
		{name: "null is not an aggregate object", entry: &AggregateStateEntry{ID: id, Version: 1, AggregateJSON: `null`}, expectedVersion: 0, want: ErrInvalidState},
		{name: "same version", entry: &AggregateStateEntry{ID: id, Version: 10, AggregateJSON: `{}`}, expectedVersion: 10, want: ErrStateVersionNotAdvanced},
		{name: "regressed version", entry: &AggregateStateEntry{ID: id, Version: 9, AggregateJSON: `{}`}, expectedVersion: 10, want: ErrStateVersionNotAdvanced},
		{name: "zero initial version", entry: &AggregateStateEntry{ID: id, Version: 0, AggregateJSON: `{}`}, expectedVersion: 0, want: ErrStateVersionNotAdvanced},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := repo.SaveState(context.Background(), tc.entry, tc.expectedVersion)
			if !errors.Is(err, tc.want) {
				t.Fatalf("SaveState error = %T %v, want errors.Is(%v)", err, err, tc.want)
			}
		})
	}
}

func TestStateOnlyOperationsCheckCancellationBeforeDatabaseAccess(t *testing.T) {
	repo := NewStateOnlyRepository(nil, DefaultOptions(), testLogger())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	entry := &AggregateStateEntry{ID: uuid.New(), Version: 1, AggregateJSON: `{}`}

	if err := repo.SaveState(ctx, entry, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("SaveState canceled error = %v, want context.Canceled", err)
	}
	if state, err := repo.LoadState(ctx, entry.ID); !errors.Is(err, context.Canceled) || state != nil {
		t.Fatalf("LoadState canceled = %#v, %v; want nil, context.Canceled", state, err)
	}
}

func TestStateOnlyTypedErrorsSupportErrorsIsAndAs(t *testing.T) {
	id := uuid.New()
	notFound := error(&StateNotFoundError{ID: id})
	if !errors.Is(notFound, ErrStateNotFound) {
		t.Fatalf("StateNotFoundError does not match ErrStateNotFound: %v", notFound)
	}
	var typedNotFound *StateNotFoundError
	if !errors.As(notFound, &typedNotFound) || typedNotFound.ID != id {
		t.Fatalf("StateNotFoundError details = %#v", typedNotFound)
	}

	invalid := error(&InvalidStateError{ID: id, Version: 7, Reason: "legacy diff"})
	if !errors.Is(invalid, ErrInvalidState) {
		t.Fatalf("InvalidStateError does not match ErrInvalidState: %v", invalid)
	}
	var typedInvalid *InvalidStateError
	if !errors.As(invalid, &typedInvalid) || typedInvalid.ID != id || typedInvalid.Version != 7 || !strings.Contains(typedInvalid.Error(), "legacy diff") {
		t.Fatalf("InvalidStateError details = %#v, error = %v", typedInvalid, invalid)
	}
}

func TestStateOnlyDocumentRoundTripAndLegacyRejection(t *testing.T) {
	id := uuid.New()
	entry := &AggregateStateEntry{
		ID:            id,
		Version:       11,
		AggregateJSON: `{"name":"full","unchanged":{"nested":true},"large":9223372036854775807}`,
	}
	encoded, err := encodeStateOnlyDocument(entry)
	if err != nil {
		t.Fatalf("encodeStateOnlyDocument: %v", err)
	}
	decoded, err := decodeStateOnlyDocument(id, 11, encoded)
	if err != nil {
		t.Fatalf("decodeStateOnlyDocument: %v", err)
	}
	assertStateJSONEqual(t, decoded, entry.AggregateJSON)

	invalidDocuments := []struct {
		name string
		raw  string
	}{
		{name: "malformed", raw: `{"state":`},
		{name: "legacy diff", raw: `{"displayName":"diff only"}`},
		{name: "legacy unmarked full object", raw: `{"id":"legacy","displayName":"full but unmarked"}`},
		{name: "wrong format", raw: `{"_dtf_state_only":"other","state":{}}`},
		{name: "missing full state", raw: `{"_dtf_state_only":"full-aggregate-v1"}`},
		{name: "non-object full state", raw: `{"_dtf_state_only":"full-aggregate-v1","state":[]}`},
		{name: "unexpected envelope field", raw: `{"_dtf_state_only":"full-aggregate-v1","state":{},"extra":true}`},
	}
	for _, tc := range invalidDocuments {
		t.Run(tc.name, func(t *testing.T) {
			state, err := decodeStateOnlyDocument(id, 4, []byte(tc.raw))
			if !errors.Is(err, ErrInvalidState) || state != "" {
				t.Fatalf("decodeStateOnlyDocument = %q, %T %v; want empty, ErrInvalidState", state, err, err)
			}
			var typed *InvalidStateError
			if !errors.As(err, &typed) || typed.ID != id || typed.Version != 4 {
				t.Fatalf("invalid state details = %#v", typed)
			}
		})
	}
}

func assertStateJSONEqual(t *testing.T, got, want string) {
	t.Helper()
	decode := func(raw string) any {
		decoder := json.NewDecoder(strings.NewReader(raw))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err != nil {
			t.Fatalf("decode JSON %q: %v", raw, err)
		}
		if decoder.More() {
			t.Fatalf("multiple JSON values in %q", raw)
		}
		return value
	}
	if !reflect.DeepEqual(decode(got), decode(want)) {
		t.Fatalf("full aggregate JSON mismatch\n got: %s\nwant: %s", got, want)
	}
}

var (
	_ EventStoreRepository = (*StateOnlyRepository)(nil)
	_ StateStore           = (*StateOnlyRepository)(nil)
)
