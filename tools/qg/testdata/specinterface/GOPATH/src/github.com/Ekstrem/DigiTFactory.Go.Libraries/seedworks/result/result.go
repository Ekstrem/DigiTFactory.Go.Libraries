package result

type OperationData struct {
	Aggregate any
	Model     any
}

type DomainOperationResult int

const (
	Success DomainOperationResult = iota
	Exception
	WithWarnings
)
