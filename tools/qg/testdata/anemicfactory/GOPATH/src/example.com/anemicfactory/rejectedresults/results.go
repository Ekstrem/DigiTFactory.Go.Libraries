package rejectedresults

import "github.com/google/uuid"

type MyID uuid.UUID

type MyError interface {
	Error() string
}

type AnemicModel struct{} // want `QG-012.*AnemicModel`

func NewAnemicModel(id MyID) *AnemicModel {
	return nil
}

func NewDefaultAnemicModel(id uuid.UUID) (*AnemicModel, MyError) {
	return nil, nil
}

func NewEmptyAnemicModel(id uuid.UUID) (*AnemicModel, error, error) {
	return nil, nil, nil
}
