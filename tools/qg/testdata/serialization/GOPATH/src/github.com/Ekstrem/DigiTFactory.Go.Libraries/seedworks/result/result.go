package result

type OperationData struct{}

func (*OperationData) GetChangedValueObjects() map[string]any { return nil }
func (*OperationData) GetOtherValueObjects() map[string]any   { return nil }

type AggregateResult struct {
	OperationData *OperationData
}
