package typefields

type AggregateProvider struct{}

type BusAdapter struct{}

type RegisterDependencies struct {
	provider *AggregateProvider
	bus      *BusAdapter
}
