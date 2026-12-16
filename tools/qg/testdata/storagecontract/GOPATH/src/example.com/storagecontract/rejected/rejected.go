package rejected

type ChatReadRepository struct{} // want "QG-302.*ChatReadRepository"

type CommandDbContext struct{} // want "QG-301.*CommandDbContext"

type GenericReadRepository[T any] struct{} // want "QG-302.*GenericReadRepository"

type ReadRepository struct{} // want "QG-302.*ReadRepository"

type SliceReadRepository []string // want "QG-302.*SliceReadRepository"
