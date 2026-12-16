package commands

import "example.com/providercontract/support"

type Service struct {
	provider support.Provider
}

func (s *Service) Run() error {
	_ = s.provider.GetAggregateAsync()   // want `QG-110.*GetAggregateAsync`
	return s.provider.GetAggregateByID() // want `QG-110.*GetAggregateByID`
}
