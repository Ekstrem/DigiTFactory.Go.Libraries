package nonregistration

type AggregateProvider struct{}

func NewAggregateProvider() *AggregateProvider { return &AggregateProvider{} }

func RegisterComponents() {
	_ = NewAggregateProvider()
}

type RegisterDependenciesHelper struct{}
