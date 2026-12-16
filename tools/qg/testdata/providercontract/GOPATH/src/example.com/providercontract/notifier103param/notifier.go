package notifier103param

import (
	domain "example.com/providercontract/domain"
	library "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/providercontractfixture"
)

type Notifier struct {
	bus *library.EventBus
}

func (n *Notifier) Execute(aggregate *domain.ChatAggregate) error {
	_ = aggregate
	return n.bus.Publish()
}
