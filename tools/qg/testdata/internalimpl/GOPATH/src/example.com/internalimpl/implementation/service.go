package implementation

type Service struct{} // want `QG-020.*Service`

type Registry[T any] struct{} // want `QG-020.*Registry`

type hidden struct{}

type Contract interface{}

type Alias = Service

type Count int
