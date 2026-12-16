package commands

import "example.com/providerscope/support"

type AcceptedFieldHandler struct {
	provider *support.AggregateProvider
}

type AcceptedFactoryHandler struct {
	store *support.Store
}

func NewAcceptedFactoryHandler(provider *support.AggregateProvider) *AcceptedFactoryHandler {
	return &AcceptedFactoryHandler{}
}

type MissingHandler struct { // want `QG-210.*MissingHandler`
	store *support.Store
}

type NestedProviderHandler struct { // want `QG-210.*NestedProviderHandler`
	dependencies Dependencies
}

type Dependencies struct {
	provider *support.AggregateProvider
}

func BuildMissingHandler(provider *support.AggregateProvider) *MissingHandler {
	return &MissingHandler{}
}

type ProviderInterfaceHandler struct {
	provider support.Provider
}
