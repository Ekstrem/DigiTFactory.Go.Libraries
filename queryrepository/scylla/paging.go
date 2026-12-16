package scylla

// PageRequest describes one native gocql driver page. PageState is an opaque
// token returned by a previous GetPageAsync call; callers must not interpret or
// modify it. PageSize zero uses Options.PageSize.
type PageRequest struct {
	PageSize  int
	PageState []byte
}

// Page is one deterministic driver page within a model_type partition. Rows
// are ordered by clustering column id. NextPageState is empty after the last
// page. As with Cassandra/Scylla generally, separate pages are not a snapshot
// across concurrent writes.
type Page[T any] struct {
	Items         []T
	NextPageState []byte
}
