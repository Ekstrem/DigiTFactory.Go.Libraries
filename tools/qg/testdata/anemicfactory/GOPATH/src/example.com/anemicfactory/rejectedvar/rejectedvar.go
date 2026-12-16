package rejectedvar

import "github.com/google/uuid"

type AnemicModel struct{} // want `QG-012.*AnemicModel`

var NewAnemicModel = func(id uuid.UUID) *AnemicModel {
	return &AnemicModel{}
}
