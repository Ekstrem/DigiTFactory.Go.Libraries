package provider102

import (
	"example.com/providercontract/support"
	library "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/providercontractfixture"
)

type AggregateProvider struct{} // want `QG-102.*AggregateProvider`

func NewAggregateProvider(events library.EventStoreRepository) *AggregateProvider {
	_ = events
	return &AggregateProvider{}
}

func (p *AggregateProvider) GetAggregate() (*support.Notifier, error) {
	return support.NewNotifier(), nil
}
