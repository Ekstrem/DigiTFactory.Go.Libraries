package pure

import (
	"database/sql"
	"os"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

type Stateful struct { // want "QG-024.*zero-field.*reason"
	reason string
}

func (s Stateful) IsSatisfiedBy(*result.OperationData) bool { return s.reason != "" }
func (s Stateful) Reason() string                           { return s.reason }
func (Stateful) DomainResult() result.DomainOperationResult { return result.Exception }

type Candidate struct{ Value string }

type InputAware struct { // want "QG-024.*zero-field.*candidate"
	candidate Candidate
}

func (InputAware) IsSatisfiedBy(*result.OperationData) bool { return true }
func (InputAware) Reason() string                           { return "input" }
func (InputAware) DomainResult() result.DomainOperationResult {
	return result.Exception
}

type Embedded struct { // want "QG-024.*zero-field.*Stateless"
	Stateless
}

func (Embedded) IsSatisfiedBy(*result.OperationData) bool { return true }
func (Embedded) Reason() string                           { return "embedded" }

type Scalar string // want "QG-024.*zero-field struct"

func (Scalar) IsSatisfiedBy(*result.OperationData) bool { return true }
func (Scalar) Reason() string                           { return "scalar" }
func (Scalar) DomainResult() result.DomainOperationResult {
	return result.Exception
}

type Database struct{} // want "QG-024.*forbidden infrastructure.*database/sql"

func (Database) IsSatisfiedBy(*result.OperationData) bool {
	var db *sql.DB
	return db == nil
}
func (Database) Reason() string { return "database" }
func (Database) DomainResult() result.DomainOperationResult {
	return result.Exception
}

type Environment struct{} // want "QG-024.*forbidden infrastructure.*os"

func (Environment) IsSatisfiedBy(*result.OperationData) bool { return true }
func (Environment) Reason() string                           { return os.Getenv("PURE_REASON") }
func (Environment) DomainResult() result.DomainOperationResult {
	return result.Exception
}
