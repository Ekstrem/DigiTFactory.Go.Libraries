package provider109missing

import (
	domain "example.com/providercontract/domain"
	"example.com/providercontract/support"
)

type AggregateProvider struct { // want `QG-109.*AggregateProvider`
	counter int
}

func (p *AggregateProvider) GetAggregate() (*support.Notifier, error) {
	_ = domain.NewDefaultChatAnemicModel()
	return support.NewNotifier(), nil
}
