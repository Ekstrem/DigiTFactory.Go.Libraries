package provideraccepted

import (
	domain "example.com/providercontract/domain"
	"example.com/providercontract/support"
	library "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/providercontractfixture"
)

type AggregateProvider struct {
	events library.EventStoreRepository
}

func NewAggregateProvider(events library.EventStoreRepository) *AggregateProvider {
	return &AggregateProvider{events: events}
}

func (p *AggregateProvider) GetAggregate() (*support.Notifier, error) {
	_ = domain.NewDefaultChatAnemicModel()
	return support.NewNotifier(), nil
}
