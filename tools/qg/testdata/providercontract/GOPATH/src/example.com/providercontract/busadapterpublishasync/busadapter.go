package busadapterpublishasync

import library "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/providercontractfixture"

type BusAdapter struct {
	bus *library.EventBus
}

func (a *BusAdapter) OnResult() error {
	return a.bus.PublishAsync()
}
