package providerwrongkind

type AggregateProvider interface {
	Run() error
}

type Notifier []int

type BusAdapter = map[string]int
