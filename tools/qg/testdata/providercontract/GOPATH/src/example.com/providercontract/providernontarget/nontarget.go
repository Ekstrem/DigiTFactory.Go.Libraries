package providernontarget

import (
	domain "example.com/providercontract/domain"
	library "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/providercontractfixture"
)

type AggregateProviderX struct{}

type NotifierX struct{}

type BusAdapterX struct{}

func (p *AggregateProviderX) Run() error {
	return nil
}

func (n *NotifierX) Run() error {
	return nil
}

func (b *BusAdapterX) Run() error {
	_ = domain.NewDefaultChatAnemicModel()
	var store library.EventStoreRepository
	_ = store
	return nil
}
