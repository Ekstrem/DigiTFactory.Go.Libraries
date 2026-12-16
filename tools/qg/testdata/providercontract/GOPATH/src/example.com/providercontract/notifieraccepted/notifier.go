package notifieraccepted

import (
	domain "example.com/providercontract/domain"
	library "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/providercontractfixture"
)

type Notifier struct {
	aggregate *domain.ChatAggregate
	bus       *library.EventBus
}

func NewNotifier(aggregate *domain.ChatAggregate, bus *library.EventBus) *Notifier {
	return &Notifier{aggregate: aggregate, bus: bus}
}

func (n *Notifier) Execute() error {
	if err := n.aggregate.ExecuteOperation(); err != nil {
		return err
	}
	return n.bus.Publish()
}
