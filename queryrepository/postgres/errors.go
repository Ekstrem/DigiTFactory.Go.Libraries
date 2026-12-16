package postgres

import "errors"

var (
	// ErrInvalidPaging reports a nil page request, a page below one, a page size
	// below one, or an offset that cannot be represented by PostgreSQL.
	ErrInvalidPaging = errors.New("invalid read model paging")

	// ErrDeleteUnsupported reports that a mapped columnar store has no real
	// tombstone mapping. It never performs a physical delete that a late replay
	// could resurrect; RS-010 is therefore not claimed by MappedReadModelStore.
	ErrDeleteUnsupported = errors.New("mapped read model delete is unsupported without a tombstone mapping")
)
