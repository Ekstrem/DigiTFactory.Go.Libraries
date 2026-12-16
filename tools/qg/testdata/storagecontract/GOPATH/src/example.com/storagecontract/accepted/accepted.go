package accepted

import (
	querypostgres "github.com/Ekstrem/DigiTFactory.Go.Libraries/queryrepository/postgres"
	seedworksrepository "github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/repository"
)

// OrderRepository does not end with the banned ReadRepository suffix.
type OrderRepository struct{}

// CustomReadRepository is a local interface, not a concrete custom implementation.
type CustomReadRepository interface {
	Find() error
}

type LibraryReadRepository = seedworksrepository.ReadRepository[any]

type FrameworkReadRepository = querypostgres.ReadRepository[any]

type LocalCommandDbContext struct{}

type CommandDbContextView struct{}

var _ = querypostgres.ReadRepository[any]{}
