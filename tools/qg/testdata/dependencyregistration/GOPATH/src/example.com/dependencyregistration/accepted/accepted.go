package accepted

type AggregateProvider struct{}

func NewAggregateProvider() *AggregateProvider { return &AggregateProvider{} }

type BusAdapter struct{}

func (BusAdapter) SubscribeDurable(topic string) {}

func RegisterDependencies() {
	_ = NewAggregateProvider()
	var bus BusAdapter
	bus.SubscribeDurable("topic")
}
