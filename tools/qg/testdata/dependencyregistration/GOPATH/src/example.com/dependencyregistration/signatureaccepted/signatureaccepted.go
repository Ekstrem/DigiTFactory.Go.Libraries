package signatureaccepted

type AggregateProvider struct{}

type Observer interface {
	Observe()
}

func RegisterDependencies(provider *AggregateProvider, observer Observer) {}
