package mongo

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

const (
	documentIDField     = "_id"
	aggregateIDField    = "aggregate_id"
	versionField        = "version"
	correlationField    = "correlation_token"
	createdAtField      = "created_at"
	updatedAtField      = "updated_at"
	aggregateJSONField  = "aggregate_json"
	boundedContextField = "bounded_context"
	commandNameField    = "command_name"
	subjectNameField    = "subject_name"
	changedValuesField  = "changed_value_objects"
	resultField         = "result"
)

// DomainEventDocument is one domain event in MongoDB. ID retains its original
// meaning: the aggregate UUID. ObjectID is the independent Mongo document key,
// so multiple versions of one aggregate never contend on _id.
type DomainEventDocument struct {
	ObjectID                primitive.ObjectID `bson:"_id" json:"documentId"`
	ID                      uuid.UUID          `bson:"aggregate_id" json:"id"`
	Version                 int64              `bson:"version" json:"version"`
	CorrelationToken        uuid.UUID          `bson:"correlation_token" json:"correlationToken"`
	BoundedContext          string             `bson:"bounded_context" json:"boundedContext"`
	CommandName             string             `bson:"command_name" json:"commandName"`
	SubjectName             string             `bson:"subject_name" json:"subjectName"`
	ChangedValueObjectsJSON string             `bson:"changed_value_objects" json:"changedValueObjects"`
	Result                  string             `bson:"result" json:"result"`
	CreatedAt               time.Time          `bson:"created_at" json:"createdAt"`
}

// SnapshotDocument is an immutable complete aggregate state at one version.
// Its ObjectID is independent from the aggregate UUID for the same reason as
// DomainEventDocument: multiple snapshot versions must not share Mongo _id.
type SnapshotDocument struct {
	ObjectID      primitive.ObjectID `bson:"_id" json:"documentId"`
	ID            uuid.UUID          `bson:"aggregate_id" json:"id"`
	Version       int64              `bson:"version" json:"version"`
	AggregateJSON string             `bson:"aggregate_json" json:"aggregateJson"`
	CreatedAt     time.Time          `bson:"created_at" json:"createdAt"`
}

// AggregateStateDocument is the current complete state used by StateOnly.
type AggregateStateDocument struct {
	ObjectID      primitive.ObjectID `bson:"_id" json:"documentId"`
	ID            uuid.UUID          `bson:"aggregate_id" json:"id"`
	Version       int64              `bson:"version" json:"version"`
	AggregateJSON string             `bson:"aggregate_json" json:"aggregateJson"`
	UpdatedAt     time.Time          `bson:"updated_at" json:"updatedAt"`
}

// Binary wire structs make every UUID a standard RFC 4122 binary subtype 4 and
// every version a BSON int64. They also prevent the driver's default handling
// of google/uuid's underlying [16]byte array from leaking into storage.
type domainEventBSON struct {
	ObjectID                primitive.ObjectID `bson:"_id"`
	AggregateID             primitive.Binary   `bson:"aggregate_id"`
	Version                 int64              `bson:"version"`
	CorrelationToken        primitive.Binary   `bson:"correlation_token"`
	BoundedContext          string             `bson:"bounded_context"`
	CommandName             string             `bson:"command_name"`
	SubjectName             string             `bson:"subject_name"`
	ChangedValueObjectsJSON string             `bson:"changed_value_objects"`
	Result                  string             `bson:"result"`
	CreatedAt               time.Time          `bson:"created_at"`
}

type snapshotBSON struct {
	ObjectID      primitive.ObjectID `bson:"_id"`
	AggregateID   primitive.Binary   `bson:"aggregate_id"`
	Version       int64              `bson:"version"`
	AggregateJSON string             `bson:"aggregate_json"`
	CreatedAt     time.Time          `bson:"created_at"`
}

type aggregateStateBSON struct {
	ObjectID      primitive.ObjectID `bson:"_id"`
	AggregateID   primitive.Binary   `bson:"aggregate_id"`
	Version       int64              `bson:"version"`
	AggregateJSON string             `bson:"aggregate_json"`
	UpdatedAt     time.Time          `bson:"updated_at"`
}

// MarshalBSON implements bson.ValueMarshaler with the explicit event schema.
func (doc DomainEventDocument) MarshalBSON() ([]byte, error) {
	if err := validateEventDocument(&doc); err != nil {
		return nil, err
	}
	return bson.Marshal(domainEventBSON{
		ObjectID:                doc.ObjectID,
		AggregateID:             uuidBinary(doc.ID),
		Version:                 doc.Version,
		CorrelationToken:        uuidBinary(doc.CorrelationToken),
		BoundedContext:          doc.BoundedContext,
		CommandName:             doc.CommandName,
		SubjectName:             doc.SubjectName,
		ChangedValueObjectsJSON: doc.ChangedValueObjectsJSON,
		Result:                  doc.Result,
		CreatedAt:               doc.CreatedAt.UTC(),
	})
}

// UnmarshalBSON implements bson.ValueUnmarshaler and rejects legacy/non-standard UUID representations.
func (doc *DomainEventDocument) UnmarshalBSON(data []byte) error {
	var stored domainEventBSON
	if err := bson.Unmarshal(data, &stored); err != nil {
		return &InvalidDocumentError{Document: "domain event", Field: "BSON", Reason: err.Error()}
	}
	aggregateID, err := decodeUUIDBinary("domain event", aggregateIDField, stored.AggregateID)
	if err != nil {
		return err
	}
	correlation, err := decodeUUIDBinary("domain event", correlationField, stored.CorrelationToken)
	if err != nil {
		return err
	}
	*doc = DomainEventDocument{
		ObjectID:                stored.ObjectID,
		ID:                      aggregateID,
		Version:                 stored.Version,
		CorrelationToken:        correlation,
		BoundedContext:          stored.BoundedContext,
		CommandName:             stored.CommandName,
		SubjectName:             stored.SubjectName,
		ChangedValueObjectsJSON: stored.ChangedValueObjectsJSON,
		Result:                  stored.Result,
		CreatedAt:               stored.CreatedAt.UTC(),
	}
	return validateEventDocument(doc)
}

// MarshalBSON implements bson.ValueMarshaler with the explicit snapshot schema.
func (doc SnapshotDocument) MarshalBSON() ([]byte, error) {
	if err := validateSnapshotDocument(&doc); err != nil {
		return nil, err
	}
	return bson.Marshal(snapshotBSON{
		ObjectID:      doc.ObjectID,
		AggregateID:   uuidBinary(doc.ID),
		Version:       doc.Version,
		AggregateJSON: doc.AggregateJSON,
		CreatedAt:     doc.CreatedAt.UTC(),
	})
}

// UnmarshalBSON implements bson.ValueUnmarshaler with strict UUID validation.
func (doc *SnapshotDocument) UnmarshalBSON(data []byte) error {
	var stored snapshotBSON
	if err := bson.Unmarshal(data, &stored); err != nil {
		return &InvalidDocumentError{Document: "snapshot", Field: "BSON", Reason: err.Error()}
	}
	aggregateID, err := decodeUUIDBinary("snapshot", aggregateIDField, stored.AggregateID)
	if err != nil {
		return err
	}
	*doc = SnapshotDocument{
		ObjectID:      stored.ObjectID,
		ID:            aggregateID,
		Version:       stored.Version,
		AggregateJSON: stored.AggregateJSON,
		CreatedAt:     stored.CreatedAt.UTC(),
	}
	return validateSnapshotDocument(doc)
}

// MarshalBSON implements bson.ValueMarshaler with the explicit current-state schema.
func (doc AggregateStateDocument) MarshalBSON() ([]byte, error) {
	if err := validateStateDocument(&doc); err != nil {
		return nil, err
	}
	return bson.Marshal(aggregateStateBSON{
		ObjectID:      doc.ObjectID,
		AggregateID:   uuidBinary(doc.ID),
		Version:       doc.Version,
		AggregateJSON: doc.AggregateJSON,
		UpdatedAt:     doc.UpdatedAt.UTC(),
	})
}

// UnmarshalBSON implements bson.ValueUnmarshaler with strict UUID validation.
func (doc *AggregateStateDocument) UnmarshalBSON(data []byte) error {
	var stored aggregateStateBSON
	if err := bson.Unmarshal(data, &stored); err != nil {
		return &InvalidDocumentError{Document: "aggregate state", Field: "BSON", Reason: err.Error()}
	}
	aggregateID, err := decodeUUIDBinary("aggregate state", aggregateIDField, stored.AggregateID)
	if err != nil {
		return err
	}
	*doc = AggregateStateDocument{
		ObjectID:      stored.ObjectID,
		ID:            aggregateID,
		Version:       stored.Version,
		AggregateJSON: stored.AggregateJSON,
		UpdatedAt:     stored.UpdatedAt.UTC(),
	}
	return validateStateDocument(doc)
}

func uuidBinary(id uuid.UUID) primitive.Binary {
	return primitive.Binary{Subtype: bson.TypeBinaryUUID, Data: append([]byte(nil), id[:]...)}
}

func decodeUUIDBinary(document, field string, value primitive.Binary) (uuid.UUID, error) {
	if value.Subtype != bson.TypeBinaryUUID || len(value.Data) != 16 {
		return uuid.Nil, &InvalidDocumentError{
			Document: document,
			Field:    field,
			Reason:   fmt.Sprintf("UUID must be BSON binary subtype 4 with 16 bytes, got subtype %d with %d bytes", value.Subtype, len(value.Data)),
		}
	}
	id, err := uuid.FromBytes(value.Data)
	if err != nil {
		return uuid.Nil, &InvalidDocumentError{Document: document, Field: field, Reason: err.Error()}
	}
	return id, nil
}

func prepareEventForSave(doc *DomainEventDocument) error {
	if err := validateEventIdentity(doc); err != nil {
		return err
	}
	if doc.ObjectID.IsZero() {
		doc.ObjectID = primitive.NewObjectID()
	}
	if doc.CreatedAt.IsZero() {
		doc.CreatedAt = time.Now().UTC()
	} else {
		doc.CreatedAt = doc.CreatedAt.UTC()
	}
	return validateEventDocument(doc)
}

func validateEventDocument(doc *DomainEventDocument) error {
	if err := validateEventIdentity(doc); err != nil {
		return err
	}
	if doc.ObjectID.IsZero() {
		return &InvalidDocumentError{Document: "domain event", Field: documentIDField, Reason: "ObjectID is required"}
	}
	if doc.CreatedAt.IsZero() {
		return &InvalidDocumentError{Document: "domain event", Field: createdAtField, Reason: "timestamp is required"}
	}
	return nil
}

func validateEventIdentity(doc *DomainEventDocument) error {
	if doc == nil {
		return &InvalidDocumentError{Document: "domain event", Field: "document", Reason: "document is nil"}
	}
	if doc.ID == uuid.Nil {
		return &InvalidDocumentError{Document: "domain event", Field: aggregateIDField, Reason: "aggregate UUID is nil"}
	}
	if doc.Version <= 0 {
		return &InvalidDocumentError{Document: "domain event", Field: versionField, Reason: "version must be positive"}
	}
	return nil
}

func newSnapshotDocument(id uuid.UUID, version int64, aggregateJSON string) (*SnapshotDocument, error) {
	doc := &SnapshotDocument{
		ObjectID:      primitive.NewObjectID(),
		ID:            id,
		Version:       version,
		AggregateJSON: aggregateJSON,
		CreatedAt:     time.Now().UTC(),
	}
	if err := validateSnapshotDocument(doc); err != nil {
		return nil, err
	}
	return doc, nil
}

func validateSnapshotDocument(doc *SnapshotDocument) error {
	if doc == nil {
		return &InvalidDocumentError{Document: "snapshot", Field: "document", Reason: "document is nil"}
	}
	if doc.ID == uuid.Nil {
		return &InvalidDocumentError{Document: "snapshot", Field: aggregateIDField, Reason: "aggregate UUID is nil"}
	}
	if doc.Version <= 0 {
		return &InvalidDocumentError{Document: "snapshot", Field: versionField, Reason: "version must be positive"}
	}
	if doc.ObjectID.IsZero() {
		return &InvalidDocumentError{Document: "snapshot", Field: documentIDField, Reason: "ObjectID is required"}
	}
	if doc.CreatedAt.IsZero() {
		return &InvalidDocumentError{Document: "snapshot", Field: createdAtField, Reason: "timestamp is required"}
	}
	if err := validateFullAggregateJSON(doc.AggregateJSON); err != nil {
		return &InvalidDocumentError{Document: "snapshot", Field: aggregateJSONField, Reason: err.Error()}
	}
	return nil
}

func validateStateDocument(doc *AggregateStateDocument) error {
	if doc == nil {
		return &InvalidStateError{Reason: "state document is nil"}
	}
	if doc.ID == uuid.Nil {
		return &InvalidStateError{Version: doc.Version, Reason: "aggregate UUID is nil"}
	}
	if doc.Version <= 0 {
		return &InvalidStateError{AggregateID: doc.ID, Version: doc.Version, Reason: "version must be positive"}
	}
	if doc.ObjectID.IsZero() {
		return &InvalidStateError{AggregateID: doc.ID, Version: doc.Version, Reason: "Mongo ObjectID is required"}
	}
	if doc.UpdatedAt.IsZero() {
		return &InvalidStateError{AggregateID: doc.ID, Version: doc.Version, Reason: "updated timestamp is required"}
	}
	if err := validateFullAggregateJSON(doc.AggregateJSON); err != nil {
		return &InvalidStateError{AggregateID: doc.ID, Version: doc.Version, Reason: err.Error()}
	}
	return nil
}
