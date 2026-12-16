package typeaccepted

type AggregateProvider struct{}

func NewAggregateProvider() *AggregateProvider { return &AggregateProvider{} }

type Notifier struct{}

type RegisterDependencies struct{}

func (RegisterDependencies) Register() {
	_ = NewAggregateProvider()
	_ = Notifier{}
}
