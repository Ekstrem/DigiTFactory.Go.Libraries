// Package postgres предоставляет PostgreSQL реализацию EventBus (outbox pattern).
package postgres

import (
	"time"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/serialization"
)

// Options — настройки PostgreSQL EventBus (outbox pattern).
type Options struct {
	// ConnectionString — строка подключения к PostgreSQL.
	ConnectionString string

	// SchemaName — схема таблицы outbox.
	SchemaName string

	// TableName — имя таблицы outbox.
	TableName string

	// PollingInterval — интервал polling необработанных событий.
	PollingInterval time.Duration

	// BatchSize — максимальное количество событий за один poll.
	BatchSize int

	// AutoCreateTable — автоматически создавать таблицу при старте.
	AutoCreateTable bool

	// ValueObjectRegistry — explicit aliases and factories for typed v1
	// ChangedValueObjects serialization. Nil supports only empty VO maps.
	ValueObjectRegistry *serialization.Registry
}

// DefaultOptions возвращает настройки по умолчанию.
func DefaultOptions() Options {
	return Options{
		SchemaName:      "public",
		TableName:       "domain_events_outbox",
		PollingInterval: 5 * time.Second,
		BatchSize:       100,
		AutoCreateTable: true,
	}
}
