package typerejectedprovider

type Observer struct{}

func (Observer) SubscribeDurable() {}

type RegisterDependencies struct{} // want `QG-105.*Provider`

func (RegisterDependencies) Register() {
	var observer Observer
	observer.SubscribeDurable()
}
