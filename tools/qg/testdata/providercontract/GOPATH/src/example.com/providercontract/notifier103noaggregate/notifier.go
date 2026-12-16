package notifier103noaggregate

import library "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/providercontractfixture"

type Notifier struct { // want `QG-103.*Notifier`
	bus *library.EventBus
}

func (n *Notifier) Execute() error {
	return n.bus.Publish()
}
