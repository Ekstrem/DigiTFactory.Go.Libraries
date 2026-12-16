package rejected

import (
	lookalike "example.com/anemicfactory/lookalike/uuid"
	"github.com/google/uuid"
)

type AnemicModel struct{} // want `QG-012.*AnemicModel`

func NewAnemicModel() *AnemicModel {
	return nil
}

func NewDefaultAnemicModel(id *uuid.UUID) *AnemicModel {
	return nil
}

func NewEmptyAnemicModel(id lookalike.UUID) *AnemicModel {
	return &AnemicModel{}
}
