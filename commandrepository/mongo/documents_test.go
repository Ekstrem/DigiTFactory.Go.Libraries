package mongo

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

const (
	fixtureObjectIDHex = "0102030405060708090a0b0c"
	fixtureAggregateID = "00112233-4455-6677-8899-aabbccddeeff"
	fixtureCorrelation = "ffeeddcc-bbaa-9988-7766-554433221100"

	eventBSONFixture = `{
		"_id":{"$oid":"0102030405060708090a0b0c"},
		"aggregate_id":{"$binary":{"base64":"ABEiM0RVZneImaq7zN3u/w==","subType":"04"}},
		"version":{"$numberLong":"9223372036854775806"},
		"correlation_token":{"$binary":{"base64":"/+7dzLuqmYh3ZlVEMyIRAA==","subType":"04"}},
		"bounded_context":"Chat",
		"command_name":"Create",
		"subject_name":"Subject",
		"changed_value_objects":"{\"name\":\"Alice\"}",
		"result":"ok",
		"created_at":{"$date":{"$numberLong":"1234"}}
	}`
	snapshotBSONFixture = `{
		"_id":{"$oid":"0102030405060708090a0b0c"},
		"aggregate_id":{"$binary":{"base64":"ABEiM0RVZneImaq7zN3u/w==","subType":"04"}},
		"version":{"$numberLong":"2"},
		"aggregate_json":"{\"count\":3}",
		"created_at":{"$date":{"$numberLong":"1234"}}
	}`
	stateBSONFixture = `{
		"_id":{"$oid":"0102030405060708090a0b0c"},
		"aggregate_id":{"$binary":{"base64":"ABEiM0RVZneImaq7zN3u/w==","subType":"04"}},
		"version":{"$numberLong":"3"},
		"aggregate_json":"{\"count\":3}",
		"updated_at":{"$date":{"$numberLong":"5678"}}
	}`
)

func TestDomainEventDocumentMatchesRawBSONFixture(t *testing.T) {
	doc := fixtureEventDocument(t)
	assertBSONRoundTripMatchesFixture(t, eventBSONFixture, &doc, func(actual *DomainEventDocument) {
		if actual.ObjectID != doc.ObjectID || actual.ID != doc.ID || actual.Version != doc.Version || actual.CorrelationToken != doc.CorrelationToken {
			t.Errorf("decoded identity = (%s, %s, %d, %s), want (%s, %s, %d, %s)", actual.ObjectID.Hex(), actual.ID, actual.Version, actual.CorrelationToken, doc.ObjectID.Hex(), doc.ID, doc.Version, doc.CorrelationToken)
		}
		if actual.BoundedContext != doc.BoundedContext || actual.CommandName != doc.CommandName || actual.SubjectName != doc.SubjectName || actual.ChangedValueObjectsJSON != doc.ChangedValueObjectsJSON || actual.Result != doc.Result || !actual.CreatedAt.Equal(doc.CreatedAt) {
			t.Errorf("decoded event = %#v, want %#v", actual, &doc)
		}
	})
}

func TestSnapshotDocumentMatchesRawBSONFixture(t *testing.T) {
	doc := SnapshotDocument{
		ObjectID:      fixtureObjectID(t),
		ID:            uuid.MustParse(fixtureAggregateID),
		Version:       2,
		AggregateJSON: `{"count":3}`,
		CreatedAt:     time.UnixMilli(1234).UTC(),
	}
	assertBSONRoundTripMatchesFixture(t, snapshotBSONFixture, &doc, func(actual *SnapshotDocument) {
		if actual.ObjectID != doc.ObjectID || actual.ID != doc.ID || actual.Version != doc.Version || actual.AggregateJSON != doc.AggregateJSON || !actual.CreatedAt.Equal(doc.CreatedAt) {
			t.Errorf("decoded snapshot = %#v, want %#v", actual, &doc)
		}
	})
}

func TestAggregateStateDocumentMatchesRawBSONFixture(t *testing.T) {
	doc := AggregateStateDocument{
		ObjectID:      fixtureObjectID(t),
		ID:            uuid.MustParse(fixtureAggregateID),
		Version:       3,
		AggregateJSON: `{"count":3}`,
		UpdatedAt:     time.UnixMilli(5678).UTC(),
	}
	assertBSONRoundTripMatchesFixture(t, stateBSONFixture, &doc, func(actual *AggregateStateDocument) {
		if actual.ObjectID != doc.ObjectID || actual.ID != doc.ID || actual.Version != doc.Version || actual.AggregateJSON != doc.AggregateJSON || !actual.UpdatedAt.Equal(doc.UpdatedAt) {
			t.Errorf("decoded state = %#v, want %#v", actual, &doc)
		}
	})
}

func TestDocumentUnmarshalRejectsNonStandardUUID(t *testing.T) {
	raw := mustRawExtJSON(t, strings.Replace(eventBSONFixture, `"subType":"04"`, `"subType":"03"`, 1))
	var doc DomainEventDocument
	err := bson.Unmarshal(raw, &doc)
	if !errors.Is(err, ErrInvalidDocument) {
		t.Fatalf("bson.Unmarshal subtype 3 error = %T %v, want ErrInvalidDocument", err, err)
	}
}

func TestPrepareEventForSaveAssignsIndependentObjectIDs(t *testing.T) {
	aggregateID := uuid.MustParse(fixtureAggregateID)
	first := &DomainEventDocument{ID: aggregateID, Version: 1}
	second := &DomainEventDocument{ID: aggregateID, Version: 2}
	if err := prepareEventForSave(first); err != nil {
		t.Fatalf("prepare first event: %v", err)
	}
	if err := prepareEventForSave(second); err != nil {
		t.Fatalf("prepare second event: %v", err)
	}
	if first.ObjectID.IsZero() || second.ObjectID.IsZero() || first.ObjectID == second.ObjectID {
		t.Fatalf("ObjectIDs = %s and %s, want independent non-zero values", first.ObjectID.Hex(), second.ObjectID.Hex())
	}
	if first.ID != aggregateID || second.ID != aggregateID {
		t.Fatal("preparing events changed the aggregate UUID")
	}
	if first.CreatedAt.IsZero() || first.CreatedAt.Location() != time.UTC || second.CreatedAt.IsZero() || second.CreatedAt.Location() != time.UTC {
		t.Fatalf("CreatedAt values were not normalized to non-zero UTC: %v, %v", first.CreatedAt, second.CreatedAt)
	}
}

func assertBSONRoundTripMatchesFixture[T any](t *testing.T, fixture string, doc *T, inspect func(*T)) {
	t.Helper()
	want := mustRawExtJSON(t, fixture)
	encoded, err := bson.Marshal(doc)
	if err != nil {
		t.Fatalf("bson.Marshal: %v", err)
	}
	if !bytes.Equal(encoded, want) {
		t.Fatalf("BSON does not match raw fixture\n got: %x\nwant: %x", encoded, []byte(want))
	}
	assertUUIDBinaryFields(t, bson.Raw(encoded))

	var decoded T
	if err := bson.Unmarshal(want, &decoded); err != nil {
		t.Fatalf("bson.Unmarshal raw fixture: %v", err)
	}
	inspect(&decoded)
}

func assertUUIDBinaryFields(t *testing.T, raw bson.Raw) {
	t.Helper()
	if raw.Lookup("_id").Type != bson.TypeObjectID {
		t.Errorf("_id type = %v, want ObjectID", raw.Lookup("_id").Type)
	}
	for _, field := range []string{"aggregate_id", "correlation_token"} {
		value := raw.Lookup(field)
		if value.Type == 0 {
			continue
		}
		if value.Type != bson.TypeBinary {
			t.Errorf("%s type = %v, want binary", field, value.Type)
			continue
		}
		subtype, data := value.Binary()
		if subtype != bson.TypeBinaryUUID || len(data) != 16 {
			t.Errorf("%s binary = subtype %#x, %d bytes; want subtype 4 and 16 bytes", field, subtype, len(data))
		}
	}
	if value := raw.Lookup("version"); value.Type != bson.TypeInt64 {
		t.Errorf("version BSON type = %v, want int64", value.Type)
	}
}

func mustRawExtJSON(t *testing.T, fixture string) bson.Raw {
	t.Helper()
	var raw bson.Raw
	if err := bson.UnmarshalExtJSON([]byte(fixture), true, &raw); err != nil {
		t.Fatalf("invalid test BSON fixture: %v", err)
	}
	return raw
}

func fixtureEventDocument(t *testing.T) DomainEventDocument {
	t.Helper()
	return DomainEventDocument{
		ObjectID:                fixtureObjectID(t),
		ID:                      uuid.MustParse(fixtureAggregateID),
		Version:                 int64(9223372036854775806),
		CorrelationToken:        uuid.MustParse(fixtureCorrelation),
		BoundedContext:          "Chat",
		CommandName:             "Create",
		SubjectName:             "Subject",
		ChangedValueObjectsJSON: `{"name":"Alice"}`,
		Result:                  "ok",
		CreatedAt:               time.UnixMilli(1234).UTC(),
	}
}

func fixtureObjectID(t *testing.T) primitive.ObjectID {
	t.Helper()
	oid, err := primitive.ObjectIDFromHex(fixtureObjectIDHex)
	if err != nil {
		t.Fatalf("ObjectID fixture: %v", err)
	}
	return oid
}
