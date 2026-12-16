package lookalike

import "example.com/providercontract/support"

type Service struct {
	provider support.Provider
}

func (s *Service) Run() error {
	return s.provider.GetAggregateLookalike()
}
