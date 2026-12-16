package localhandler

import "example.com/providercontract/support"

type OrderHandler struct {
	provider support.Provider
}

func (h *OrderHandler) Handle() error {
	return h.provider.GetAggregate() // want `QG-110.*GetAggregate`
}
