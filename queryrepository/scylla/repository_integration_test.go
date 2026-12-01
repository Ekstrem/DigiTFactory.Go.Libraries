//go:build integration

package scylla

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/characteristics"
	"github.com/gocql/gocql"
	"github.com/google/uuid"
)

type integrationReadModel struct {
	ID       uuid.UUID `json:"id"`
	Version  int64     `json:"version"`
	Text     string    `json:"text"`
	Number   int64     `json:"number"`
	Nullable *string   `json:"nullable"`
}

func integrationID(model integrationReadModel) uuid.UUID  { return model.ID }
func integrationVersion(model integrationReadModel) int64 { return model.Version }

func TestIntegrationCRUDTwoModelTypesAndExplicitLateReplay(t *testing.T) {
	session, opts := newIntegrationScylla(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	sharedID := uuid.New()
	messageStore := NewReadModelStore(session, opts, "messages", integrationID, nil)
	auditStore := NewReadModelStore(session, opts, "audit", integrationID, nil)
	messages := NewReadRepository[integrationReadModel](session, opts, "messages", nil)
	audit := NewReadRepository[integrationReadModel](session, opts, "audit", nil)
	message := integrationReadModel{ID: sharedID, Text: "Привет 🌍", Number: 9223372036854775807, Nullable: nil}
	auditRow := integrationReadModel{ID: sharedID, Text: "same UUID, another type", Number: 2}
	if err := messageStore.UpsertAsync(ctx, message); err != nil {
		t.Fatalf("upsert message: %v", err)
	}
	if err := auditStore.UpsertAsync(ctx, auditRow); err != nil {
		t.Fatalf("upsert audit with shared UUID: %v", err)
	}
	gotMessage, err := messages.GetByIDAsync(ctx, sharedID)
	if err != nil || !reflect.DeepEqual(gotMessage, message) {
		t.Fatalf("message round trip = %#v, %v; want %#v", gotMessage, err, message)
	}
	gotAudit, err := audit.GetByIDAsync(ctx, sharedID)
	if err != nil || !reflect.DeepEqual(gotAudit, auditRow) {
		t.Fatalf("audit round trip = %#v, %v; want %#v", gotAudit, err, auditRow)
	}
	if count, err := messages.CountAsync(ctx); err != nil || count != 1 {
		t.Fatalf("message count = %d, %v", count, err)
	}
	if count, err := audit.CountAsync(ctx); err != nil || count != 1 {
		t.Fatalf("audit count = %d, %v", count, err)
	}

	if err := messageStore.DeleteAsync(ctx, sharedID); err != nil {
		t.Fatalf("delete only message: %v", err)
	}
	if _, err := messages.GetByIDAsync(ctx, sharedID); !errors.Is(err, gocql.ErrNotFound) {
		t.Fatalf("deleted message error = %v, want gocql.ErrNotFound", err)
	}
	if _, err := messages.GetByIDAsync(ctx, uuid.New()); !errors.Is(err, gocql.ErrNotFound) {
		t.Fatalf("absent message error = %v, want gocql.ErrNotFound", err)
	}
	if got, err := audit.GetByIDAsync(ctx, sharedID); err != nil || got.Text != auditRow.Text {
		t.Fatalf("DeleteAsync crossed model types: %#v, %v", got, err)
	}
	if count, err := audit.CountAsync(ctx); err != nil || count != 1 {
		t.Fatalf("audit count after message delete = %d, %v", count, err)
	}

	// Unversioned delete is intentionally physical, not a tombstone. This test
	// documents the reduced guarantee instead of claiming late-replay safety.
	late := integrationReadModel{ID: sharedID, Version: 1, Text: "late old replay"}
	if err := messageStore.UpsertAsync(ctx, late); err != nil {
		t.Fatalf("explicit late replay: %v", err)
	}
	if got, err := messages.GetByIDAsync(ctx, sharedID); err != nil || got.Text != late.Text {
		t.Fatalf("documented unversioned resurrection = %#v, %v", got, err)
	}

	table, err := qualifiedTableName(opts)
	if err != nil {
		t.Fatal(err)
	}
	nullID := uuid.New()
	if err := session.Query(fmt.Sprintf(`INSERT INTO %s (model_type, id, data) VALUES (?, ?, NULL)`, table), "messages", cqlUUID(nullID)).WithContext(ctx).Exec(); err != nil {
		t.Fatalf("insert CQL NULL fixture: %v", err)
	}
	if _, err := messages.GetByIDAsync(ctx, nullID); !errors.Is(err, ErrNullData) {
		t.Fatalf("CQL NULL error = %v", err)
	}
	invalidID := uuid.New()
	if err := session.Query(fmt.Sprintf(`INSERT INTO %s (model_type, id, data) VALUES (?, ?, ?)`, table), "messages", cqlUUID(invalidID), "{broken").WithContext(ctx).Exec(); err != nil {
		t.Fatalf("insert invalid JSON fixture: %v", err)
	}
	if _, err := messages.GetByIDAsync(ctx, invalidID); err == nil {
		t.Fatal("invalid JSON was accepted")
	}
	nullJSONID := uuid.New()
	if err := session.Query(fmt.Sprintf(`INSERT INTO %s (model_type, id, data) VALUES (?, ?, 'null')`, table), "messages", cqlUUID(nullJSONID)).WithContext(ctx).Exec(); err != nil {
		t.Fatalf("insert JSON null fixture: %v", err)
	}
	pointerRepository := NewReadRepository[*integrationReadModel](session, opts, "messages", nil)
	if got, err := pointerRepository.GetByIDAsync(ctx, nullJSONID); err != nil || got != nil {
		t.Fatalf("JSON null = %#v, %v; want nil, nil", got, err)
	}
}

func TestIntegrationDriverPagingCountAndNumberedPagingUnsupported(t *testing.T) {
	session, opts := newIntegrationScylla(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	store := NewReadModelStore(session, opts, "paged", integrationID, nil)
	repo := NewReadRepository[integrationReadModel](session, opts, "paged", nil)
	ids := []uuid.UUID{
		uuid.MustParse("00000000-0000-0000-0000-000000000001"),
		uuid.MustParse("00000000-0000-0000-0000-000000000002"),
		uuid.MustParse("00000000-0000-0000-0000-000000000003"),
		uuid.MustParse("00000000-0000-0000-0000-000000000004"),
		uuid.MustParse("00000000-0000-0000-0000-000000000005"),
	}
	for i := len(ids) - 1; i >= 0; i-- {
		if err := store.UpsertAsync(ctx, integrationReadModel{ID: ids[i], Text: fmt.Sprintf("row-%d", i+1)}); err != nil {
			t.Fatalf("upsert paging row %s: %v", ids[i], err)
		}
	}

	var got []uuid.UUID
	request := PageRequest{PageSize: 2}
	pageCount := 0
	for {
		page, err := repo.GetPageAsync(ctx, request)
		if err != nil {
			t.Fatalf("GetPageAsync page %d: %v", pageCount+1, err)
		}
		pageCount++
		for _, item := range page.Items {
			got = append(got, item.ID)
		}
		if len(page.NextPageState) == 0 {
			break
		}
		if pageCount > 10 {
			t.Fatal("driver paging did not terminate")
		}
		request.PageState = page.NextPageState
	}
	if !reflect.DeepEqual(got, ids) {
		t.Fatalf("paged IDs = %v, want deterministic %v", got, ids)
	}
	if pageCount != 3 {
		t.Errorf("page count = %d, want 3", pageCount)
	}
	if count, err := repo.CountAsync(ctx); err != nil || count != int64(len(ids)) {
		t.Fatalf("CountAsync = %d, %v; want %d", count, err, len(ids))
	}
	if items, err := repo.GetAllAsync(ctx, characteristics.NewPaging(1, 2)); !errors.Is(err, ErrNumberedPagingUnsupported) || items != nil {
		t.Fatalf("numbered paging = %#v, %v", items, err)
	}
}

func TestIntegrationVersionedUpsertRacesAndLateReplay(t *testing.T) {
	session, opts := newIntegrationScylla(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	store := NewVersionedReadModelStore(session, opts, "versioned", integrationID, integrationVersion, nil)
	repo := NewReadRepository[integrationReadModel](session, opts, "versioned", nil)
	id := uuid.New()
	if err := store.UpsertAsync(ctx, integrationReadModel{ID: id, Version: 1, Text: "initial"}); err != nil {
		t.Fatalf("initial versioned insert: %v", err)
	}

	for round := 0; round < 8; round++ {
		low := int64(2 + round*2)
		high := low + 1
		start := make(chan struct{})
		errs := make(chan error, 2)
		var writers sync.WaitGroup
		for _, version := range []int64{low, high} {
			version := version
			writers.Add(1)
			go func() {
				defer writers.Done()
				<-start
				errs <- store.UpsertAsync(ctx, integrationReadModel{ID: id, Version: version, Text: fmt.Sprintf("v%d", version)})
			}()
		}
		close(start)
		writers.Wait()
		close(errs)
		for err := range errs {
			if err != nil && !errors.Is(err, ErrVersionConflict) {
				t.Fatalf("round %d concurrent upsert: %v", round, err)
			}
		}
		got, err := repo.GetByIDAsync(ctx, id)
		if err != nil || got.Version != high {
			t.Fatalf("round %d winner = %#v, %v; want version %d", round, got, err, high)
		}
	}

	lastVersion := int64(17)
	for _, stale := range []integrationReadModel{
		{ID: id, Version: 2, Text: "late replay"},
		{ID: id, Version: lastVersion, Text: "same-version conflicting replay"},
	} {
		if err := store.UpsertAsync(ctx, stale); !errors.Is(err, ErrVersionConflict) {
			t.Errorf("stale/same version %d error = %v, want ErrVersionConflict", stale.Version, err)
		}
	}
	if err := store.DeleteAsync(ctx, id); !errors.Is(err, ErrDeleteUnsupported) {
		t.Fatalf("versioned delete = %v, want ErrDeleteUnsupported", err)
	}
	got, err := repo.GetByIDAsync(ctx, id)
	if err != nil || got.Version != lastVersion || got.Text != "v17" {
		t.Fatalf("versioned final row = %#v, %v", got, err)
	}
}

func TestIntegrationCanceledOperationsReturnContextCauseWithoutWrites(t *testing.T) {
	session, opts := newIntegrationScylla(t)
	setupCtx, setupCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer setupCancel()
	store := NewReadModelStore(session, opts, "cancel", integrationID, nil)
	repo := NewReadRepository[integrationReadModel](session, opts, "cancel", nil)
	id := uuid.New()
	original := integrationReadModel{ID: id, Text: "original"}
	if err := store.UpsertAsync(setupCtx, original); err != nil {
		t.Fatalf("setup upsert: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := repo.GetByIDAsync(ctx, id); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled GetByIDAsync = %v", err)
	}
	if _, err := repo.GetPageAsync(ctx, PageRequest{}); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled GetPageAsync = %v", err)
	}
	if _, err := repo.CountAsync(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled CountAsync = %v", err)
	}
	if err := store.UpsertAsync(ctx, integrationReadModel{ID: id, Text: "must not write"}); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled UpsertAsync = %v", err)
	}
	if err := store.DeleteAsync(ctx, id); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled DeleteAsync = %v", err)
	}
	if got, err := repo.GetByIDAsync(setupCtx, id); err != nil || got.Text != original.Text {
		t.Fatalf("row changed by canceled operations: %#v, %v", got, err)
	}
}

func TestIntegrationLegacySchemaDetectionAndExplicitMigration(t *testing.T) {
	session, opts := newIntegrationScylla(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	legacyOpts := opts
	legacyOpts.TableName = "legacy_projections"
	legacyTable, err := qualifiedTableName(legacyOpts)
	if err != nil {
		t.Fatal(err)
	}
	createLegacy := fmt.Sprintf(`CREATE TABLE %s (id uuid PRIMARY KEY, data text, model_type text, updated_at timestamp)`, legacyTable)
	if err := session.Query(createLegacy).WithContext(ctx).Exec(); err != nil {
		t.Fatalf("create explicit legacy fixture: %v", err)
	}
	if err := ValidateSchema(ctx, session, legacyOpts); !errors.Is(err, ErrLegacySchema) {
		t.Fatalf("ValidateSchema legacy error = %v", err)
	}
	if err := InitializeSchemaContext(ctx, session, legacyOpts, nil); !errors.Is(err, ErrLegacySchema) {
		t.Fatalf("InitializeSchemaContext legacy error = %v", err)
	}

	models := []integrationReadModel{
		{ID: uuid.New(), Text: "legacy one", Nullable: nil},
		{ID: uuid.New(), Text: "legacy two 🌍"},
	}
	for _, model := range models {
		data, err := json.Marshal(model)
		if err != nil {
			t.Fatal(err)
		}
		if err := session.Query(fmt.Sprintf(`INSERT INTO %s (id, data, model_type, updated_at) VALUES (?, ?, ?, toTimestamp(now()))`, legacyTable), cqlUUID(model.ID), string(data), "messages").WithContext(ctx).Exec(); err != nil {
			t.Fatalf("insert legacy fixture %s: %v", model.ID, err)
		}
	}
	if err := MigrateLegacySchema(ctx, session, opts, legacyOpts.TableName, nil); err != nil {
		t.Fatalf("explicit migration: %v", err)
	}
	repo := NewReadRepository[integrationReadModel](session, opts, "messages", nil)
	for _, want := range models {
		if got, err := repo.GetByIDAsync(ctx, want.ID); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("migrated row = %#v, %v; want %#v", got, err, want)
		}
	}
	// Identical target JSON makes an interrupted migration resumable without
	// overwriting or changing the target version.
	if err := MigrateLegacySchema(ctx, session, opts, legacyOpts.TableName, nil); err != nil {
		t.Fatalf("idempotent migration retry: %v", err)
	}
	var sourceCount int64
	if err := session.Query(fmt.Sprintf(`SELECT COUNT(*) FROM %s`, legacyTable)).WithContext(ctx).Scan(&sourceCount); err != nil || sourceCount != 2 {
		t.Fatalf("migration modified/dropped source: count=%d err=%v", sourceCount, err)
	}

	store := NewReadModelStore(session, opts, "messages", integrationID, nil)
	changed := models[0]
	changed.Text = "target changed independently"
	if err := store.UpsertAsync(ctx, changed); err != nil {
		t.Fatalf("create migration conflict: %v", err)
	}
	if err := MigrateLegacySchema(ctx, session, opts, legacyOpts.TableName, nil); !errors.Is(err, ErrMigrationConflict) {
		t.Fatalf("migration conflict error = %v", err)
	}
}

func newIntegrationScylla(t *testing.T) (*gocql.Session, Options) {
	t.Helper()
	configured := strings.TrimSpace(os.Getenv("DTF_TEST_SCYLLA"))
	if configured == "" {
		t.Fatal("DTF_TEST_SCYLLA is required for integration tests; set host[:port] (or 1 for 127.0.0.1:9042); refusing to skip an explicitly selected integration job")
	}
	if configured == "1" || strings.EqualFold(configured, "true") {
		configured = "127.0.0.1:9042"
	}
	host := configured
	port := 9042
	if strings.Contains(configured, ":") {
		parsedHost, parsedPort, err := net.SplitHostPort(configured)
		if err != nil {
			t.Fatalf("parse DTF_TEST_SCYLLA host[:port]: %v", err)
		}
		host = parsedHost
		port, err = strconv.Atoi(parsedPort)
		if err != nil || port < 1 || port > 65535 {
			t.Fatalf("invalid DTF_TEST_SCYLLA port %q", parsedPort)
		}
	}
	cluster := gocql.NewCluster(host)
	cluster.Port = port
	cluster.Consistency = gocql.Quorum
	cluster.ConnectTimeout = 5 * time.Second
	cluster.Timeout = 15 * time.Second
	session, err := cluster.CreateSession()
	if err != nil {
		t.Fatalf("DTF_TEST_SCYLLA is explicitly configured but Scylla/Cassandra is unavailable: %v", err)
	}
	opts := DefaultOptions()
	opts.ContactPoints = []string{host}
	opts.Port = port
	opts.Keyspace = "dtf_go_scylla_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	opts.AutoCreateSchema = true
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cleanupCancel()
		if err := session.Query(fmt.Sprintf(`DROP KEYSPACE IF EXISTS "%s"`, opts.Keyspace)).WithContext(cleanupCtx).Exec(); err != nil {
			t.Errorf("drop disposable Scylla keyspace: %v", err)
		}
		session.Close()
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := InitializeSchemaContext(ctx, session, opts, nil); err != nil {
		t.Fatalf("initialize real Scylla schema: %v", err)
	}
	return session, opts
}
