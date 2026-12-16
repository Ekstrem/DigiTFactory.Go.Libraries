package handlers

import "example.com/providerscope/support"

type HTTPHandler struct {
	store *support.Store
}

type ProviderHandler struct { // want `QG-211.*ProviderHandler`
	provider *support.AggregateProvider
}
