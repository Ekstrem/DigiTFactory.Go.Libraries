package application

import "example.com/providerscope/support"

type AcceptedHandler struct {
	provider *support.AggregateProvider
}

type MissingHandler struct { // want `QG-210.*MissingHandler`
	store *support.Store
}
