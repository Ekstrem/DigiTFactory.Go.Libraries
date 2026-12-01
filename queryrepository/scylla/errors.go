package scylla

import "errors"

var (
	// ErrInvalidOptions reports an unsafe/empty identifier, an empty model type,
	// an invalid page-size default, or invalid replication/LWT settings.
	ErrInvalidOptions = errors.New("invalid scylla options")

	// ErrInvalidPaging reports invalid numbered paging or a negative driver page size.
	ErrInvalidPaging = errors.New("invalid scylla paging")

	// ErrNumberedPagingUnsupported is returned by GetAllAsync. Cassandra/Scylla
	// does not support efficient numbered offsets; use GetPageAsync and its opaque
	// NextPageState instead.
	ErrNumberedPagingUnsupported = errors.New("numbered paging is unsupported by scylla; use driver paging state")

	// ErrNullData reports a CQL NULL in the JSON document column. JSON "null" is
	// a separate, valid document and is not mapped to this error.
	ErrNullData = errors.New("scylla read model data is CQL NULL")

	// ErrVersionConflict reports an atomic LWT rejection because the stored
	// version is greater than or equal to the supplied version.
	ErrVersionConflict = errors.New("scylla read model version conflict")

	// ErrDeleteUnsupported is returned by versioned stores. DeleteAsync has no
	// version parameter, so it cannot write a safely ordered tombstone.
	ErrDeleteUnsupported = errors.New("versioned scylla delete is unsupported without a versioned tombstone")

	// ErrLegacySchema reports the original id uuid PRIMARY KEY layout. That table
	// cannot isolate equal UUIDs belonging to different model types and cannot be
	// changed in place; migrate it explicitly to a new composite-key table.
	ErrLegacySchema = errors.New("legacy scylla id-only primary key is incompatible")

	// ErrSchemaMismatch reports a missing table or any primary-key layout other
	// than PRIMARY KEY (model_type, id).
	ErrSchemaMismatch = errors.New("scylla read model schema mismatch")

	// ErrMigrationConflict reports an existing, different target row. Explicit
	// migration never overwrites a target document.
	ErrMigrationConflict = errors.New("scylla legacy migration target conflict")

	// ErrNilContext reports a nil context rather than passing it to gocql.
	ErrNilContext = errors.New("scylla operation requires a non-nil context")
)
