package application

import "example.com/providercontract/support"

type Handler struct {
	provider support.Provider
}

func (h *Handler) Handle() error {
	return h.provider.GetAggregate() // want `QG-110.*GetAggregate`
}
