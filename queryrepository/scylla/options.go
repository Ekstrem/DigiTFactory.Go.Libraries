// Package scylla provides ScyllaDB/Cassandra read-model storage.
package scylla

import (
	"fmt"
	"regexp"

	"github.com/gocql/gocql"
)

const defaultDriverPageSize = 100

var (
	cqlIdentifierPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	replicationPattern   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.]*$`)
)

// Options configures ScyllaDB/Cassandra read-model storage.
type Options struct {
	// ContactPoints contains ScyllaDB/Cassandra contact points.
	ContactPoints []string

	// Port is the ScyllaDB/Cassandra native transport port.
	Port int

	// Keyspace is the keyspace name.
	Keyspace string

	// TableName is the read-model table name.
	TableName string

	// ReplicationStrategy is the keyspace replication strategy class.
	ReplicationStrategy string

	// ReplicationFactor is the keyspace replication factor.
	ReplicationFactor int

	// AutoCreateSchema enables InitializeSchema keyspace/table creation.
	AutoCreateSchema bool

	// PageSize is the default native driver page size. Zero selects 100.
	PageSize int

	// SerialConsistency is used by LWT operations. Zero selects LOCAL_SERIAL;
	// SERIAL is also supported.
	SerialConsistency gocql.SerialConsistency
}

// DefaultOptions returns the default settings.
func DefaultOptions() Options {
	return Options{
		ContactPoints:       []string{"localhost"},
		Port:                9042,
		Keyspace:            "read_models",
		TableName:           "projections",
		ReplicationStrategy: "SimpleStrategy",
		ReplicationFactor:   1,
		AutoCreateSchema:    true,
		PageSize:            defaultDriverPageSize,
		SerialConsistency:   gocql.LocalSerial,
	}
}

func normalizeOptions(opts Options) (Options, error) {
	if !cqlIdentifierPattern.MatchString(opts.Keyspace) {
		return opts, fmt.Errorf("%w: invalid keyspace %q", ErrInvalidOptions, opts.Keyspace)
	}
	if !cqlIdentifierPattern.MatchString(opts.TableName) {
		return opts, fmt.Errorf("%w: invalid table name %q", ErrInvalidOptions, opts.TableName)
	}
	if opts.PageSize == 0 {
		opts.PageSize = defaultDriverPageSize
	}
	if opts.PageSize < 0 {
		return opts, fmt.Errorf("%w: page size %d", ErrInvalidOptions, opts.PageSize)
	}
	if opts.SerialConsistency == 0 {
		opts.SerialConsistency = gocql.LocalSerial
	}
	if opts.SerialConsistency != gocql.Serial && opts.SerialConsistency != gocql.LocalSerial {
		return opts, fmt.Errorf("%w: serial consistency %d", ErrInvalidOptions, opts.SerialConsistency)
	}
	return opts, nil
}

func normalizeSchemaOptions(opts Options) (Options, error) {
	opts, err := normalizeOptions(opts)
	if err != nil {
		return opts, err
	}
	if !replicationPattern.MatchString(opts.ReplicationStrategy) {
		return opts, fmt.Errorf("%w: invalid replication strategy %q", ErrInvalidOptions, opts.ReplicationStrategy)
	}
	if opts.ReplicationFactor < 1 {
		return opts, fmt.Errorf("%w: replication factor %d", ErrInvalidOptions, opts.ReplicationFactor)
	}
	return opts, nil
}

func qualifiedTableName(opts Options) (string, error) {
	if !cqlIdentifierPattern.MatchString(opts.Keyspace) || !cqlIdentifierPattern.MatchString(opts.TableName) {
		return "", fmt.Errorf("%w: invalid qualified table %q.%q", ErrInvalidOptions, opts.Keyspace, opts.TableName)
	}
	return fmt.Sprintf(`"%s"."%s"`, opts.Keyspace, opts.TableName), nil
}

func quoteIdentifier(identifier string) (string, error) {
	if !cqlIdentifierPattern.MatchString(identifier) {
		return "", fmt.Errorf("%w: invalid identifier %q", ErrInvalidOptions, identifier)
	}
	return `"` + identifier + `"`, nil
}
