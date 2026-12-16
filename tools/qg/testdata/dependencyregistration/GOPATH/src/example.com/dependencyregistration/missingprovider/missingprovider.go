package missingprovider

type Notifier struct{}

func (Notifier) SubscribeDurable() {}

func RegisterDependencies() { // want `QG-105.*Provider`
	var notifier Notifier
	notifier.SubscribeDurable()
}
