package unrelated

type AggregateProvider struct{}

func NewAggregateProvider() *AggregateProvider { return &AggregateProvider{} }

type Notifier struct{}

func SubscribeDurable() {}

func RegisterDependencies() { // want `QG-105.*missing`
	_ = 1
}
