package busadapteraccepted

import library "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/providercontractfixture"

type BusAdapter struct {
	bus *library.EventBus
}

func NewBusAdapter(bus *library.EventBus) *BusAdapter {
	return &BusAdapter{bus: bus}
}

func (a *BusAdapter) OnResult() error {
	return a.bus.Publish()
}
