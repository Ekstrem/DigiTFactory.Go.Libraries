package postgres

import (
	"fmt"
	"regexp"
	"strings"
)

var safePostgreSQLIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// eventStoreNames contains only validated, quoted PostgreSQL identifiers.
// Values are never accepted directly as SQL fragments.
type eventStoreNames struct {
	schema          string
	domainEvents    string
	snapshots       string
	aggregateStates string

	id                   string
	version              string
	correlationToken     string
	boundedContext       string
	commandName          string
	subjectName          string
	changedValueObjects  string
	result               string
	createdAt            string
	aggregateJSON        string
	updatedAt            string
	domainEventColumns   string
	correlationIndexName string
	createdAtIndexName   string
	snapshotIDIndexName  string
}

func (o Options) eventStoreNames() (eventStoreNames, error) {
	schema, err := quotePostgreSQLIdentifier(o.SchemaName)
	if err != nil {
		return eventStoreNames{}, fmt.Errorf("event store schema: %w", err)
	}

	var physical struct {
		domainEvents       string
		snapshots          string
		aggregateStates    string
		id                 string
		version            string
		correlationToken   string
		boundedContext     string
		commandName        string
		subjectName        string
		changedValueObject string
		result             string
		createdAt          string
		aggregateJSON      string
		updatedAt          string
		correlationIndex   string
		createdAtIndex     string
		snapshotIDIndex    string
	}

	switch o.NamingMode {
	case GoLegacy:
		physical.domainEvents = "domain_events"
		physical.snapshots = "snapshots"
		physical.aggregateStates = "aggregate_states"
		physical.id = "id"
		physical.version = "version"
		physical.correlationToken = "correlation_token"
		physical.boundedContext = "bounded_context"
		physical.commandName = "command_name"
		physical.subjectName = "subject_name"
		physical.changedValueObject = "changed_value_objects"
		physical.result = "result"
		physical.createdAt = "created_at"
		physical.aggregateJSON = "aggregate_json"
		physical.updatedAt = "updated_at"
		physical.correlationIndex = "ix_domain_events_correlation"
	case DotNetV1:
		physical.domainEvents = "DomainEvents"
		physical.snapshots = "Snapshots"
		physical.aggregateStates = "AggregateStates"
		physical.id = "Id"
		physical.version = "Version"
		physical.correlationToken = "CorrelationToken"
		physical.boundedContext = "BoundedContext"
		physical.commandName = "CommandName"
		physical.subjectName = "SubjectName"
		physical.changedValueObject = "ChangedValueObjectsJson"
		physical.result = "Result"
		physical.createdAt = "CreatedAt"
		physical.aggregateJSON = "AggregateJson"
		physical.updatedAt = "UpdatedAt"
		physical.correlationIndex = "IX_DomainEvents_CorrelationToken"
		physical.createdAtIndex = "IX_DomainEvents_CreatedAt"
		physical.snapshotIDIndex = "IX_Snapshots_Id"
	default:
		return eventStoreNames{}, fmt.Errorf("unknown schema naming mode %d", o.NamingMode)
	}

	// Every remaining identifier comes from the fixed mode tables above, not
	// from caller-provided SQL. Validate them through the same boundary anyway.
	quote := quoteStaticPostgreSQLIdentifier
	names := eventStoreNames{
		schema:               schema,
		domainEvents:         schema + "." + quote(physical.domainEvents),
		snapshots:            schema + "." + quote(physical.snapshots),
		aggregateStates:      schema + "." + quote(physical.aggregateStates),
		id:                   quote(physical.id),
		version:              quote(physical.version),
		correlationToken:     quote(physical.correlationToken),
		boundedContext:       quote(physical.boundedContext),
		commandName:          quote(physical.commandName),
		subjectName:          quote(physical.subjectName),
		changedValueObjects:  quote(physical.changedValueObject),
		result:               quote(physical.result),
		createdAt:            quote(physical.createdAt),
		aggregateJSON:        quote(physical.aggregateJSON),
		updatedAt:            quote(physical.updatedAt),
		correlationIndexName: quote(physical.correlationIndex),
	}
	if physical.createdAtIndex != "" {
		names.createdAtIndexName = quote(physical.createdAtIndex)
	}
	if physical.snapshotIDIndex != "" {
		names.snapshotIDIndexName = quote(physical.snapshotIDIndex)
	}
	names.domainEventColumns = strings.Join([]string{
		names.id,
		names.version,
		names.correlationToken,
		names.boundedContext,
		names.commandName,
		names.subjectName,
		names.changedValueObjects,
		names.result,
		names.createdAt,
	}, ", ")
	return names, nil
}

func quotePostgreSQLIdentifier(identifier string) (string, error) {
	// Restrict dynamic names to ASCII, single PostgreSQL identifiers. In
	// particular, dots, quotes, whitespace, comments and semicolons are denied.
	// PostgreSQL's 63-byte identifier limit is safe because this grammar is ASCII.
	if len(identifier) == 0 || len(identifier) > 63 || !safePostgreSQLIdentifier.MatchString(identifier) {
		return "", fmt.Errorf("unsafe PostgreSQL identifier %q", identifier)
	}
	return `"` + identifier + `"`, nil
}

func quoteStaticPostgreSQLIdentifier(identifier string) string {
	quoted, err := quotePostgreSQLIdentifier(identifier)
	if err != nil {
		panic(fmt.Sprintf("invalid built-in PostgreSQL identifier: %v", err))
	}
	return quoted
}
