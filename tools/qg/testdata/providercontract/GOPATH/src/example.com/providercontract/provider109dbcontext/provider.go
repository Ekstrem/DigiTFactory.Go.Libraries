package provider109dbcontext

import (
	domain "example.com/providercontract/domain"
	"example.com/providercontract/support"
	library "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/providercontractfixture"
)

type CommandDbContext struct{}

type AggregateProvider struct { // want `QG-109.*AggregateProvider`
	events library.EventStoreRepository
}

func NewAggregateProvider(events library.EventStoreRepository, db *CommandDbContext) *AggregateProvider {
	_ = db
	return &AggregateProvider{events: events}
}

func (p *AggregateProvider) GetAggregate() (*support.Notifier, error) {
	_ = domain.NewDefaultChatAnemicModel()
	return support.NewNotifier(), nil
}
