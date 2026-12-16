package cross

import "github.com/google/uuid"

type AnemicModel struct{}

type DefaultAnemicModel struct{} // want `QG-012.*DefaultAnemicModel`

// Valid for AnemicModel, but the result is not the DefaultAnemicModel target.
func NewDefaultAnemicModel(id uuid.UUID) *AnemicModel {
	return &AnemicModel{}
}
