package typerejected

type AggregateProvider struct{}

func NewAggregateProvider() *AggregateProvider { return &AggregateProvider{} }

type RegisterDependencies struct{} // want `QG-105.*observer`

func (RegisterDependencies) Register() {
	_ = NewAggregateProvider()
}
