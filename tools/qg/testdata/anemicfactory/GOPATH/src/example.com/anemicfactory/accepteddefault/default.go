package accepteddefault

import "github.com/google/uuid"

type DefaultAnemicModel struct{}

func NewEmptyAnemicModel(id uuid.UUID) (DefaultAnemicModel, error) {
	return DefaultAnemicModel{}, nil
}

// One invalid candidate must not hide another valid candidate.
func NewDefaultAnemicModel() *DefaultAnemicModel {
	return nil
}
