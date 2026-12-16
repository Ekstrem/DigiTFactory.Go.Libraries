package notifier103nopublish

import domain "example.com/providercontract/domain"

type Notifier struct { // want `QG-103.*Notifier`
	aggregate *domain.ChatAggregate
}

func (n *Notifier) Execute() error {
	_ = n.aggregate
	return nil
}
