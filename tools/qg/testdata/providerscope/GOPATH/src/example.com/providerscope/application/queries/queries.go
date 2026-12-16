package queries

import "example.com/providerscope/support"

type GetOrderHandler struct { // want `QG-211.*GetOrderHandler`
	provider *support.AggregateProvider
}

type ListOrdersHandler struct {
	store *support.Store
}
