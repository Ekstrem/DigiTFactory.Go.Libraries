package tacticalpatterns

type Aggregate struct{}

func NewAggregate(scope any) *Aggregate { return &Aggregate{} }
