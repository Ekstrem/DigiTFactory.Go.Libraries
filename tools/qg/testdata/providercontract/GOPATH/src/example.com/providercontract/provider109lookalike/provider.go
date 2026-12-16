package provider109lookalike

import (
	domain "example.com/providercontract/domain"
	lookalike "example.com/providercontract/lookalike/library"
	"example.com/providercontract/support"
)

type AggregateProvider struct { // want `QG-109.*AggregateProvider`
	events lookalike.EventStoreRepository
}

func NewAggregateProvider(events lookalike.EventStoreRepository) *AggregateProvider {
	return &AggregateProvider{events: events}
}

func (p *AggregateProvider) GetAggregate() (*support.Notifier, error) {
	_ = domain.NewDefaultChatAnemicModel()
	return support.NewNotifier(), nil
}
