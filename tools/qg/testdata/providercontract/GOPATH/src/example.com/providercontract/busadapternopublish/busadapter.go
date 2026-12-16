package busadapternopublish

type BusAdapter struct{} // want `QG-104.*BusAdapter`

func (a *BusAdapter) OnResult() error {
	return nil
}
