package support

type Notifier struct{}

func NewNotifier() *Notifier {
	return &Notifier{}
}

type Provider interface {
	GetAggregate() error
	GetAggregateAsync() error
	GetAggregateByID() error
	GetAggregateByIDAsync() error
	GetAggregateByVersion() error
	GetAggregateLookalike() error
}
