package skipped

import "github.com/google/uuid"

type TestOnlyAnemicModel struct {
	Exported string
}

func (TestOnlyAnemicModel) ID() uuid.UUID { return uuid.Nil }

func (ProductionModel) SetTestOnly(string) {}
