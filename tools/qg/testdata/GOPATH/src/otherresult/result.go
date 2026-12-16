package otherresult

type OperationData struct{}

type DomainOperationResult int

const (
	Success DomainOperationResult = iota
	WithWarnings
	Exception
)
