package skipped

type TestOnlyAggregate struct {
	Exported string
}

func (a *Aggregate) TestOnlyBad() int { return 0 }
