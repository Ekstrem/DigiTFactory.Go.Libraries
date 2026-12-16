package busadapterpersistasync

import library "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/providercontractfixture"

type BusAdapter struct { // want `QG-104.*BusAdapter`
	bus   *library.EventBus
	store library.EventStoreRepository
}

func (a *BusAdapter) OnResult() error {
	if err := a.store.UpsertAsync(); err != nil {
		return err
	}
	return a.bus.PublishAsync()
}
