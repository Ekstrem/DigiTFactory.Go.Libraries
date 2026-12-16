package provider109readrepo

import (
	domain "example.com/providercontract/domain"
	"example.com/providercontract/support"
	library "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/providercontractfixture"
)

type OrderReadRepository struct{}

type AggregateProvider struct { // want `QG-109.*AggregateProvider`
	events library.EventStoreRepository
	read   *OrderReadRepository
}

func (p *AggregateProvider) GetAggregate() (*support.Notifier, error) {
	_ = domain.NewDefaultChatAnemicModel()
	return support.NewNotifier(), nil
}
