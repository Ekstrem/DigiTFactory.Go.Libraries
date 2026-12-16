package acceptedvalue

import "github.com/google/uuid"

type AnemicModel struct{}

type ID = uuid.UUID

func NewAnemicModel(id ID) AnemicModel {
	return AnemicModel{}
}
