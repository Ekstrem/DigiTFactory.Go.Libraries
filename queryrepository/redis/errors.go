package redis

import "errors"

var (
	// ErrInvalidPaging reports nil paging, page or page size below one, or an
	// offset that cannot be represented by int64.
	ErrInvalidPaging = errors.New("invalid read model paging")

	// ErrEmptyReadModel reports a present Redis value whose JSON payload is empty
	// or contains only whitespace. Missing values instead wrap redis.Nil.
	ErrEmptyReadModel = errors.New("empty read model JSON")
)
