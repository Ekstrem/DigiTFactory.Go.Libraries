package missingobserver

type AggregateProvider struct{}

func NewAggregateProvider() *AggregateProvider { return &AggregateProvider{} }

func RegisterDependencies() { // want `QG-105.*observer`
	_ = NewAggregateProvider()
}
