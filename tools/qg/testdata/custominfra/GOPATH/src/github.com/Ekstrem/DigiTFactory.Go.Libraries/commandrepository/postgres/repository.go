package postgres

type EventStoreRepository interface {
	GetByID(id string) ([]string, error)
	SaveEvent(id string, value string) error
}
