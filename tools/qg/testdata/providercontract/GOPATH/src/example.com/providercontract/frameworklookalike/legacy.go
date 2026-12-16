package frameworklookalike

type AggregateProvider struct{} // want `QG-101.*AggregateProvider` `QG-102.*AggregateProvider` `QG-109.*AggregateProvider`

type Notifier struct{} // want `QG-103.*Notifier`

type BusAdapter struct{} // want `QG-104.*BusAdapter`
