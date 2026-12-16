package postgres

type EventStoreRepository interface {
	Store(string) error
}
