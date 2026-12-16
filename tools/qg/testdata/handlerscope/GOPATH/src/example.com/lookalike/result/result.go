package result

type AggregateResult struct{}

func NewAggregateResultSuccess(data any, bc any) *AggregateResult { return nil }
func NewAggregateResultException(data any, bc any, reasons []string) *AggregateResult {
	return nil
}
func NewAggregateResultWithWarnings(data any, bc any, reasons []string) *AggregateResult {
	return nil
}
