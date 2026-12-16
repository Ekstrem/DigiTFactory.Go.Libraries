package rejecteddefault

import "github.com/google/uuid"

type DefaultAnemicModel struct{} // want `QG-012.*DefaultAnemicModel`

func NewAnemicModel(id uuid.UUID) *DefaultAnemicModel {
	return &DefaultAnemicModel{}
}
