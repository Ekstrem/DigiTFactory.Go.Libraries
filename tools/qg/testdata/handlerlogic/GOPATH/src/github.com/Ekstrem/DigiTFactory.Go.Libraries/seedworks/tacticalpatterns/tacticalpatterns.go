package tacticalpatterns

type Aggregate struct{}

func NewAggregate(scope any) *Aggregate { return &Aggregate{} }

func Commit[T any](aggregate T, model T, command any) any { return nil }
