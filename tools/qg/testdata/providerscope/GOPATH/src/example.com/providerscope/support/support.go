package support

type AggregateProvider struct{}

type LoggerProvider struct{}

type Provider interface {
	GetAggregate() error
}

type Store struct{}
