package httpapi

import (
	"context"

	"example.com/orders/domain"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
)

type Executor interface {
	Execute(ctx context.Context, command domain.CreateOrder) (*result.AggregateResult, error)
}

type Handler struct {
	executor Executor
}

type Response struct {
	Result *result.AggregateResult
}

func NewHandler(executor Executor) Handler {
	return Handler{executor: executor}
}

func (h Handler) Handle(ctx context.Context, command domain.CreateOrder) (Response, error) {
	aggregate, err := h.executor.Execute(ctx, command)
	if err != nil {
		return Response{}, err
	}
	return Response{Result: aggregate}, nil
}
