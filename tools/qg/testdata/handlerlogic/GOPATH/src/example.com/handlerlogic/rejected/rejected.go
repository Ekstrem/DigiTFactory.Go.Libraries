package rejected

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"

type AggregateBuilderHandler struct{}

func (AggregateBuilderHandler) Build() *tacticalpatterns.Aggregate {
	return tacticalpatterns.NewAggregate(nil) // want `QG-202.*NewAggregate`
}

type Helper struct{}

type UserValidator struct{}

type StateAssertion struct{}

type TypeReferenceHandler struct {
	validator UserValidator  // want `QG-203.*UserValidator`
	assertion StateAssertion // want `QG-203.*StateAssertion`
}

type FieldReferenceHandler struct {
	HandledValidator Helper
}

func (h FieldReferenceHandler) Run() {
	_ = h.HandledValidator // want `QG-203.*HandledValidator`
}

type MethodReferenceHelper struct{}

func (MethodReferenceHelper) RunValidator() {}

func (MethodReferenceHelper) CheckAssertion() {}

type MethodReferenceHandler struct {
	helper MethodReferenceHelper
}

func (h MethodReferenceHandler) Run() {
	h.helper.RunValidator()   // want `QG-203.*RunValidator`
	h.helper.CheckAssertion() // want `QG-203.*CheckAssertion`
}

type ArgumentHandler struct{}

func (ArgumentHandler) Handle(v UserValidator) {} // want `QG-203.*UserValidator`

type ResultHandler struct{}

func (ResultHandler) Result() StateAssertion { // want `QG-203.*StateAssertion`
	panic("not implemented")
}
