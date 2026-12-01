//go:build integration && dotnetoracle

package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type oracleEvent struct {
	ID                      uuid.UUID `json:"id"`
	Version                 int64     `json:"version"`
	CorrelationToken        uuid.UUID `json:"correlationToken"`
	BoundedContext          string    `json:"boundedContext"`
	CommandName             string    `json:"commandName"`
	SubjectName             string    `json:"subjectName"`
	ChangedValueObjectsJSON string    `json:"changedValueObjectsJson"`
	Result                  string    `json:"result"`
	CreatedAt               time.Time `json:"createdAt"`
}

func TestDotNetGoPostgresBidirectionalProcessParity(t *testing.T) {
	oracle := os.Getenv("DTF_TEST_DOTNET_ORACLE")
	if oracle == "" {
		t.Fatal("DTF_TEST_DOTNET_ORACLE is required with dotnetoracle tag (no skip)")
	}
	if _, err := exec.LookPath("dotnet"); err != nil {
		t.Fatalf("dotnet is required with dotnetoracle tag: %v", err)
	}
	pool := newIntegrationPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	opts := DefaultOptions()
	opts.NamingMode = DotNetV1
	opts.SchemaName = "Commands"
	if err := InitializeSchema(ctx, pool, opts, testLogger()); err != nil {
		t.Fatalf("InitializeSchema: %v", err)
	}
	connectionString := oracleNpgsqlConnection(t, ctx, pool)
	id := uuid.New()
	correlation := uuid.New()
	runOracle(t, ctx, connectionString, "write", id, correlation)

	raw := NewFullEventSourcingRepository(pool, opts, testLogger())
	written, err := raw.GetByID(ctx, id)
	if err != nil {
		t.Fatalf("Go read .NET events: %v", err)
	}
	if len(written) != 2 || written[0].Version != 101 || written[1].Version != 202 {
		t.Fatalf("Go read .NET versions = %#v, want [101,202]", written)
	}
	assertOracleChangedJSON(t, written[0].ChangedValueObjectsJSON, "Привет 😀", 9007199254740993)
	assertOracleChangedJSON(t, written[1].ChangedValueObjectsJSON, "Второй", 9223372036854775806)

	third := &DomainEventEntry{
		ID: id, Version: 303, CorrelationToken: uuid.New(), BoundedContext: "Chat",
		CommandName: "GoAppend", SubjectName: "@DR",
		ChangedValueObjectsJSON: `{"text":"Go третий","number":9223372036854775807}`,
		Result:                  "Success",
	}
	if err := raw.SaveEventExpected(ctx, third, 202); err != nil {
		t.Fatalf("Go SaveEventExpected after .NET history: %v", err)
	}

	readBack := runOracle(t, ctx, connectionString, "read", id, correlation)
	var events []oracleEvent
	if err := json.Unmarshal(readBack, &events); err != nil {
		t.Fatalf("decode .NET read JSON: %v", err)
	}
	if len(events) != 3 || events[2].Version != 303 || events[2].CommandName != "GoAppend" ||
		events[2].SubjectName != "@DR" || events[2].Result != "Success" {
		t.Fatalf(".NET read-back events = %#v", events)
	}
	assertOracleChangedJSON(t, events[2].ChangedValueObjectsJSON, "Go третий", 9223372036854775807)
}

func runOracle(t *testing.T, ctx context.Context, connectionString, operation string, id, correlation uuid.UUID) []byte {
	t.Helper()
	command := exec.CommandContext(ctx, "dotnet", os.Getenv("DTF_TEST_DOTNET_ORACLE"), operation, id.String(), correlation.String())
	command.Env = append(os.Environ(), "DTF_ORACLE_NPGSQL="+connectionString)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf(".NET oracle %s failed: %v: %s", operation, err, output)
	}
	return output
}

func oracleNpgsqlConnection(t *testing.T, ctx context.Context, pool interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}) string {
	t.Helper()
	dsn := os.Getenv("DTF_TEST_POSTGRES")
	if dsn == "" {
		dsn = defaultIntegrationPostgresDSN
	}
	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse integration DSN: %v", err)
	}
	if err := pool.QueryRow(ctx, "SELECT current_database()").Scan(&config.Database); err != nil {
		t.Fatalf("read disposable database name: %v", err)
	}
	sslMode := "Disable"
	if config.TLSConfig != nil {
		sslMode = "Require"
	}
	return "Host=" + oracleConnValue(config.Host) +
		";Port=" + fmt.Sprintf("%d", config.Port) +
		";Database=" + oracleConnValue(config.Database) +
		";Username=" + oracleConnValue(config.User) +
		";Password=" + oracleConnValue(config.Password) +
		";SSL Mode=" + sslMode
}

func oracleConnValue(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func assertOracleChangedJSON(t *testing.T, payload, wantText string, wantNumber int64) {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(payload))
	decoder.UseNumber()
	var changed map[string]any
	if err := decoder.Decode(&changed); err != nil {
		t.Fatalf("decode changed JSON: %v", err)
	}
	number, ok := changed["number"].(json.Number)
	if changed["text"] != wantText || !ok || number.String() != fmt.Sprintf("%d", wantNumber) {
		t.Fatalf("changed JSON = %#v, want text=%q number=%d", changed, wantText, wantNumber)
	}
}
