package accepted

import (
	"context"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/repository"
	"github.com/google/uuid"
)

type ReadPort interface {
	Load(ctx context.Context, id uuid.UUID) (repository.ReadModel, error)
}

type Service struct {
	port ReadPort
}

func NewService(port ReadPort) Service {
	return Service{port: port}
}

func (s Service) Handle(ctx context.Context, id uuid.UUID) (repository.ReadModel, error) {
	return s.port.Load(ctx, id)
}
