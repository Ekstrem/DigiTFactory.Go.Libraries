// Package postgres предоставляет PostgreSQL реализацию Event Store.
package postgres

import "github.com/Ekstrem/DigiTFactory.Go.Libraries/commandrepository"

// SchemaNamingMode selects the physical PostgreSQL identifiers used by the
// event store. The zero value is deliberately GoLegacy for compatibility.
type SchemaNamingMode uint8

const (
	// GoLegacy addresses the original lower-case snake_case Go schema.
	GoLegacy SchemaNamingMode = iota
	// DotNetV1 addresses the quoted PascalCase schema used by .NET/Chat.
	// Set SchemaName to "Commands" when attaching to the standard Chat schema.
	DotNetV1
)

// Options — настройки PostgreSQL Event Store.
type Options struct {
	// Strategy — стратегия хранения событий.
	Strategy commandrepository.EventStoreStrategy

	// SnapshotInterval — интервал создания snapshot (только для SnapshotAfterN).
	SnapshotInterval int

	// SchemaName — имя схемы PostgreSQL для таблиц Event Store.
	// It is validated as one identifier and always quoted in SQL.
	SchemaName string

	// NamingMode — физический вариант имён таблиц и столбцов.
	// GoLegacy remains the default; DotNetV1 uses PascalCase identifiers.
	NamingMode SchemaNamingMode
}

// DefaultOptions возвращает настройки по умолчанию.
func DefaultOptions() Options {
	return Options{
		Strategy:         commandrepository.FullEventSourcing,
		SnapshotInterval: 10,
		SchemaName:       "commands",
		NamingMode:       GoLegacy,
	}
}
