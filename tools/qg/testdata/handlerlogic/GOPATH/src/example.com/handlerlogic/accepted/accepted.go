package accepted

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"

type Service interface {
	Handle() error
}

type Handler struct {
	service Service
}

func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Handle() error {
	if h == nil || h.service == nil {
		return nil
	}
	return h.service.Handle()
}

type Validator struct{}

type DomainValidator struct{}

type OtherService struct {
	validator DomainValidator
}

func (s *OtherService) Use(v Validator) DomainValidator {
	return DomainValidator{}
}

type AggregateFactoryCaller struct{}

func (AggregateFactoryCaller) Build() *tacticalpatterns.Aggregate {
	return tacticalpatterns.NewAggregate(nil)
}

type CommitHandler struct{}

func (CommitHandler) Run() any {
	return tacticalpatterns.Commit(CommitHandler{}, CommitHandler{}, nil)
}
