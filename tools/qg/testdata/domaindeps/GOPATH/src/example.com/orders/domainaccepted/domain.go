package domainaccepted

import (
	_ "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/characteristics"
	_ "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/definition"
	_ "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/events"
	_ "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/invariants"
	_ "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/result"
	_ "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/serialization"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	"github.com/google/uuid"
)

type Order struct{}

func (Order) ID() uuid.UUID                   { return uuid.Nil }
func (Order) Version() int64                  { return 1 }
func (Order) CorrelationToken() uuid.UUID     { return uuid.Nil }
func (Order) CommandName() string             { return "order.create" }
func (Order) SubjectName() string             { return "order" }
func (Order) GetValueObjects() map[string]any { return map[string]any{} }

var _ tacticalpatterns.AnemicModel = Order{}
