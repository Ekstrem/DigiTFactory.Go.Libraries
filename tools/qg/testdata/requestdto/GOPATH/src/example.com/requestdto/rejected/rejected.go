package rejected

import (
	"time"

	"example.com/requestdto/domain"
	"example.com/requestdto/domainish"
	"example.com/requestdto/entities"
	"example.com/requestdto/entitieslookalike"
	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/tacticalpatterns"
	"github.com/google/uuid"
)

type LegacyCommand struct { // want `QG-206.*LegacyCommand`
	Name string
	At   time.Time
}

func (LegacyCommand) ID() uuid.UUID      { return uuid.Nil }
func (LegacyCommand) SeedVersion() int64 { return 1 }

var _ tacticalpatterns.AnemicModel = LegacyCommand{}

type PointerQuery struct { // want `QG-206.*PointerQuery`
	Name string
}

func (*PointerQuery) ID() uuid.UUID      { return uuid.Nil }
func (*PointerQuery) SeedVersion() int64 { return 1 }

type OrderAlias = domain.Order

type WrappedCommand struct {
	Order   *domain.Order           // want `QG-206.*Order`
	Orders  []domain.Order          // want `QG-206.*Orders`
	ByKey   map[string]domain.Order // want `QG-206.*ByKey`
	Keyed   map[domain.Order]string // want `QG-206.*Keyed`
	Fixed   [2]domain.Order         // want `QG-206.*Fixed`
	Aliased OrderAlias              // want `QG-206.*Aliased`
	Name    string
	ID      uuid.UUID
	When    time.Time
}

type EntityCommand struct {
	Customer entities.Customer // want `QG-206.*Customer`
	Plain    entities.Plain    // want `QG-206.*Plain`
	Name     string
}

type EmbeddedQuery struct {
	domain.Order // want `QG-206.*Order`
}

type LookalikeCommand struct {
	Customer entitieslookalike.Customer
	Value    domainish.Value
	Name     string
	ID       uuid.UUID
	When     time.Time
}

type EntityHolder struct {
	Order domain.Order
}

type AliasCommand = LegacyCommand

type RequestCommand interface {
	Handle() error
}

type DefinedIntCommand int
