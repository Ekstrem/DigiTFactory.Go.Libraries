package domain

import (
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	"github.com/google/uuid"
)

type Model struct {
	id uuid.UUID
}

func (m *Model) ID() uuid.UUID                   { return m.id }
func (m *Model) Version() int64                  { return 0 }
func (m *Model) CorrelationToken() uuid.UUID     { return uuid.Nil }
func (m *Model) CommandName() string             { return "SendMessage" }
func (m *Model) SubjectName() string             { return "Chat" }
func (m *Model) Invariants() map[string]any      { return map[string]any{} }
func (m *Model) GetValueObjects() map[string]any { return map[string]any{} }

var _ tacticalpatterns.AnemicModel = (*Model)(nil)

// exceptionRule and warningRule mirror current Chat.Go. They structurally
// implement invariants.BusinessOperationSpecification through exact result
// types while invariants itself is deliberately absent from the import graph.
type exceptionRule struct {
	check  func(*result.OperationData) bool
	reason string
}

func (r exceptionRule) IsSatisfiedBy(data *result.OperationData) bool {
	return r.check != nil && r.check(data)
}

func (r exceptionRule) Reason() string { return r.reason }

func (r exceptionRule) DomainResult() result.DomainOperationResult { return result.Exception }

type warningRule struct {
	check  func(*result.OperationData) bool
	reason string
}

func (r warningRule) IsSatisfiedBy(data *result.OperationData) bool {
	return r.check != nil && r.check(data)
}

func (r warningRule) Reason() string { return r.reason }

func (r warningRule) DomainResult() result.DomainOperationResult { return result.WithWarnings }

type VolumeRule struct{}

func (VolumeRule) IsSatisfiedBy(*result.OperationData) bool { return true }
func (VolumeRule) Reason() string                           { return "" }
func (VolumeRule) DomainResult() result.DomainOperationResult {
	return result.Exception
}

type ShippingSpec struct{}

func (ShippingSpec) IsSatisfiedBy(*result.OperationData) bool { return true }
func (ShippingSpec) Reason() string                           { return "" }
func (ShippingSpec) DomainResult() result.DomainOperationResult {
	return result.Exception
}

type OrderSpecification struct{}

func (OrderSpecification) IsSatisfiedBy(*result.OperationData) bool { return true }
func (OrderSpecification) Reason() string                           { return "" }
func (OrderSpecification) DomainResult() result.DomainOperationResult {
	return result.Exception
}

type PlainRule struct{} // want `QG-016.*PlainRule`

type PlainSpec struct{} // want `QG-016.*PlainSpec`

type PlainSpecification struct{} // want `QG-016.*PlainSpecification`

type PlainValidator struct{} // want `QG-016.*PlainValidator`

type PlainAssertion struct{} // want `QG-016.*PlainAssertion`

// Interfaces themselves are not targets even in a domain package.
type SomeRule interface{}
