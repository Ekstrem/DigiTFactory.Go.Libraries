package httpapi

import "example.com/providerscope/support"

type FactoryHandler struct { // want `QG-211.*FactoryHandler`
	store *support.Store
}

func NewFactoryHandler(provider *support.AggregateProvider) *FactoryHandler {
	return &FactoryHandler{}
}

type UnrelatedProviderHandler struct {
	logger *support.LoggerProvider
}

type Aggregator struct {
	provider *support.AggregateProvider
}

type InterfaceHandler interface {
	Handle(provider *support.AggregateProvider)
}
