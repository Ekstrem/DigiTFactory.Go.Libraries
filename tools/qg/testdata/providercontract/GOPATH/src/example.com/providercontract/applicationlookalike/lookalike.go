package applicationlookalike

import "example.com/providercontract/support"

type OrderService struct {
	provider support.Provider
}

func (s *OrderService) Handle() error {
	return s.provider.GetAggregate()
}
