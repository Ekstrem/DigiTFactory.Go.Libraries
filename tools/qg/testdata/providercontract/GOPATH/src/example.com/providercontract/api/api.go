package api

import "example.com/providercontract/support"

type Service struct {
	provider support.Provider
}

func (s *Service) Run() error {
	return s.provider.GetAggregateByVersion() // want `QG-110.*GetAggregateByVersion`
}
