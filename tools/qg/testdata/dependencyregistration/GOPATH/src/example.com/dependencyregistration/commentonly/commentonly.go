package commentonly

func RegisterDependencies() { // want `QG-105.*missing`
	// NewAggregateProvider SubscribeDurable Observer Notifier BusAdapter
	_ = "NewAggregateProvider SubscribeDurable Observer Notifier BusAdapter"
}
