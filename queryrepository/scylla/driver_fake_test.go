package scylla

import (
	"context"
	"errors"
	"testing"

	"github.com/gocql/gocql"
)

var errUnexpectedQuery = errors.New("unexpected CQL query")

type fakeSession struct {
	t       *testing.T
	planned []*fakeQuery
	queries []*fakeQuery
}

func newFakeSession(t *testing.T, queries ...*fakeQuery) *fakeSession {
	t.Helper()
	return &fakeSession{t: t, planned: queries}
}

func (s *fakeSession) Query(statement string, values ...any) cqlQuery {
	if len(s.planned) == 0 {
		s.t.Fatalf("unexpected query: %s", statement)
		return &fakeQuery{statement: statement, values: values}
	}
	q := s.planned[0]
	s.planned = s.planned[1:]
	q.statement = statement
	q.values = append([]any(nil), values...)
	s.queries = append(s.queries, q)
	return q
}

func (s *fakeSession) assertDrained() {
	s.t.Helper()
	if len(s.planned) != 0 {
		s.t.Fatalf("%d planned queries were not executed", len(s.planned))
	}
}

type fakeQuery struct {
	statement         string
	values            []any
	ctx               context.Context
	pageSize          int
	pageState         []byte
	pageStateSet      bool
	serialConsistency gocql.SerialConsistency
	scan              func(dest ...any) error
	scanErr           error
	execErr           error
	iter              cqlIter
	mapScanCAS        func(dest map[string]any) (bool, error)
	scanCAS           func(dest ...any) (bool, error)
}

func (q *fakeQuery) WithContext(ctx context.Context) cqlQuery {
	q.ctx = ctx
	return q
}

func (q *fakeQuery) PageSize(size int) cqlQuery {
	q.pageSize = size
	return q
}

func (q *fakeQuery) PageState(state []byte) cqlQuery {
	q.pageState = append([]byte(nil), state...)
	q.pageStateSet = true
	return q
}

func (q *fakeQuery) SerialConsistency(consistency gocql.SerialConsistency) cqlQuery {
	q.serialConsistency = consistency
	return q
}

func (q *fakeQuery) Exec() error { return q.execErr }

func (q *fakeQuery) Scan(dest ...any) error {
	if q.scanErr != nil {
		return q.scanErr
	}
	if q.scan != nil {
		return q.scan(dest...)
	}
	return errUnexpectedQuery
}

func (q *fakeQuery) Iter() cqlIter {
	if q.iter != nil {
		return q.iter
	}
	return &fakeIter{closeErr: errUnexpectedQuery}
}

func (q *fakeQuery) MapScanCAS(dest map[string]any) (bool, error) {
	if q.mapScanCAS != nil {
		return q.mapScanCAS(dest)
	}
	return false, errUnexpectedQuery
}

func (q *fakeQuery) ScanCAS(dest ...any) (bool, error) {
	if q.scanCAS != nil {
		return q.scanCAS(dest...)
	}
	return false, errUnexpectedQuery
}

type fakeIter struct {
	rows      []func(dest ...any) error
	index     int
	pageState []byte
	closeErr  error
}

func (i *fakeIter) Scan(dest ...any) bool {
	if i.index >= len(i.rows) {
		return false
	}
	row := i.rows[i.index]
	i.index++
	return row(dest...) == nil
}

func (i *fakeIter) Close() error { return i.closeErr }

func (i *fakeIter) PageState() []byte { return append([]byte(nil), i.pageState...) }

func jsonRow(data *string) func(dest ...any) error {
	return func(dest ...any) error {
		target, ok := dest[0].(**string)
		if !ok {
			return errUnexpectedQuery
		}
		*target = data
		return nil
	}
}

func stringPointer(value string) *string { return &value }
