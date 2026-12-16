package provider101

import (
	domain "example.com/providercontract/domain"
	library "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/providercontractfixture"
)

type AggregateProvider struct{} // want `QG-101.*AggregateProvider`

func NewAggregateProvider(events library.EventStoreRepository) *AggregateProvider {
	_ = events
	return &AggregateProvider{}
}

func (p *AggregateProvider) Load() error {
	_ = domain.NewDefaultChatAnemicModel()
	return nil
}
