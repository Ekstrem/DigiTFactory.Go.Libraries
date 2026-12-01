package scylla

import (
	"context"

	"github.com/gocql/gocql"
	"github.com/google/uuid"
)

// The small driver interfaces keep all CQL and bind behavior unit-testable.
// Public constructors still accept *gocql.Session.
type cqlSession interface {
	Query(statement string, values ...any) cqlQuery
}

type cqlQuery interface {
	WithContext(ctx context.Context) cqlQuery
	PageSize(size int) cqlQuery
	PageState(state []byte) cqlQuery
	SerialConsistency(consistency gocql.SerialConsistency) cqlQuery
	Exec() error
	Scan(dest ...any) error
	Iter() cqlIter
	MapScanCAS(dest map[string]any) (bool, error)
	ScanCAS(dest ...any) (bool, error)
}

type cqlIter interface {
	Scan(dest ...any) bool
	Close() error
	PageState() []byte
}

type gocqlSessionAdapter struct {
	session *gocql.Session
}

func wrapSession(session *gocql.Session) cqlSession {
	if session == nil {
		return nil
	}
	return gocqlSessionAdapter{session: session}
}

func (s gocqlSessionAdapter) Query(statement string, values ...any) cqlQuery {
	return gocqlQueryAdapter{query: s.session.Query(statement, values...)}
}

type gocqlQueryAdapter struct {
	query *gocql.Query
}

func (q gocqlQueryAdapter) WithContext(ctx context.Context) cqlQuery {
	return gocqlQueryAdapter{query: q.query.WithContext(ctx)}
}

func (q gocqlQueryAdapter) PageSize(size int) cqlQuery {
	return gocqlQueryAdapter{query: q.query.PageSize(size)}
}

func (q gocqlQueryAdapter) PageState(state []byte) cqlQuery {
	return gocqlQueryAdapter{query: q.query.PageState(state)}
}

func (q gocqlQueryAdapter) SerialConsistency(consistency gocql.SerialConsistency) cqlQuery {
	return gocqlQueryAdapter{query: q.query.SerialConsistency(consistency)}
}

func (q gocqlQueryAdapter) Exec() error { return q.query.Exec() }

func (q gocqlQueryAdapter) Scan(dest ...any) error { return q.query.Scan(dest...) }

func (q gocqlQueryAdapter) Iter() cqlIter { return q.query.Iter() }

func (q gocqlQueryAdapter) MapScanCAS(dest map[string]any) (bool, error) {
	return q.query.MapScanCAS(dest)
}

func (q gocqlQueryAdapter) ScanCAS(dest ...any) (bool, error) {
	return q.query.ScanCAS(dest...)
}

// cqlUUID converts explicitly at the driver boundary: gocql does not marshal
// google/uuid.UUID directly as a CQL uuid value.
func cqlUUID(id uuid.UUID) gocql.UUID {
	return gocql.UUID(id)
}
