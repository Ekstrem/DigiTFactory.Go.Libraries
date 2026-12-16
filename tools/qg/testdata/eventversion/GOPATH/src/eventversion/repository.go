package eventversion

type Repository interface {
	GetEventCount() (int64, error)
}

type SingleRepository interface {
	GetEventCount() int64
}

type ConcreteRepository struct{}

func (ConcreteRepository) GetEventCount() (int64, error) { return 0, nil }

type RenamedRepository interface {
	GetEventCountValue() int64
}

type StringRepository interface {
	GetEventCount() string
}

type CounterHolder struct {
	GetEventCount func() int64
}
