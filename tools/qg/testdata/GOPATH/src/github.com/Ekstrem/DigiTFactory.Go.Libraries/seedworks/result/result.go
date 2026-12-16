package result

type OperationData struct{}

type AggregateResult struct {
	OperationData *OperationData
	ResultStatus  DomainOperationResult
}

func NewAggregateResultSuccess(data *OperationData, bc any) *AggregateResult { return nil }
func NewAggregateResultException(data *OperationData, bc any, reasons []string) *AggregateResult {
	return nil
}
func NewAggregateResultWithWarnings(data *OperationData, bc any, reasons []string) *AggregateResult {
	return nil
}

type DomainOperationResult int

const (
	Success DomainOperationResult = iota
	WithWarnings
	Exception
	Unknown DomainOperationResult = 99
)
