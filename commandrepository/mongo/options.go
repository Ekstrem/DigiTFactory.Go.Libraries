// Package mongo provides MongoDB event-store strategies with explicit BSON identity mapping.
package mongo

import (
	"fmt"
	"strings"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/commandrepository"
)

// Options configures the MongoDB event store.
type Options struct {
	// ConnectionString is used by applications when connecting a Mongo client.
	ConnectionString string
	// DatabaseName is the logical event-store database.
	DatabaseName string
	// Strategy selects FullEventSourcing, SnapshotAfterN, or StateOnly.
	Strategy commandrepository.EventStoreStrategy
	// SnapshotInterval creates a snapshot at every Nth stored-event ordinal.
	SnapshotInterval int
	// EventsCollection stores DomainEventDocument values.
	EventsCollection string
	// SnapshotsCollection stores SnapshotDocument values.
	SnapshotsCollection string
	// StatesCollection stores AggregateStateDocument values.
	StatesCollection string
}

// DefaultOptions returns the original defaults with a FullES strategy.
func DefaultOptions() Options {
	return Options{
		ConnectionString:    "mongodb://localhost:27017",
		DatabaseName:        "event_store",
		Strategy:            commandrepository.FullEventSourcing,
		SnapshotInterval:    10,
		EventsCollection:    "domain_events",
		SnapshotsCollection: "snapshots",
		StatesCollection:    "aggregate_states",
	}
}

// withDefaults fills only zero/empty values. Non-empty invalid values are
// retained so validate can report them rather than silently replacing them.
func (o Options) withDefaults() Options {
	defaults := DefaultOptions()
	if o.ConnectionString == "" {
		o.ConnectionString = defaults.ConnectionString
	}
	if o.DatabaseName == "" {
		o.DatabaseName = defaults.DatabaseName
	}
	if o.SnapshotInterval == 0 {
		o.SnapshotInterval = defaults.SnapshotInterval
	}
	if o.EventsCollection == "" {
		o.EventsCollection = defaults.EventsCollection
	}
	if o.SnapshotsCollection == "" {
		o.SnapshotsCollection = defaults.SnapshotsCollection
	}
	if o.StatesCollection == "" {
		o.StatesCollection = defaults.StatesCollection
	}
	return o
}

func (o Options) validate() error {
	switch o.Strategy {
	case commandrepository.FullEventSourcing, commandrepository.SnapshotAfterN, commandrepository.StateOnly:
	default:
		return fmt.Errorf("%w: unknown strategy %d", ErrInvalidOptions, o.Strategy)
	}
	if o.SnapshotInterval <= 0 {
		return fmt.Errorf("%w: SnapshotInterval must be positive, got %d", ErrInvalidOptions, o.SnapshotInterval)
	}
	for name, value := range map[string]string{
		"DatabaseName":        o.DatabaseName,
		"EventsCollection":    o.EventsCollection,
		"SnapshotsCollection": o.SnapshotsCollection,
		"StatesCollection":    o.StatesCollection,
	} {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%w: %s cannot be blank", ErrInvalidOptions, name)
		}
		if strings.ContainsRune(value, '\x00') {
			return fmt.Errorf("%w: %s contains a NUL byte", ErrInvalidOptions, name)
		}
	}
	return nil
}
