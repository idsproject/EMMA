package data_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"gopkg.in/yaml.v3"

	"github.com/idsproject/emma/internal/data"
)

func TestMigrationURL(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"postgres://u:p@h:5432/db?sslmode=disable", "x-migrations-table=go_schema_migrations", false},
		{"postgres://u@h/db?x-migrations-table=go_schema_migrations&search_path=emma", "x-migrations-table=go_schema_migrations", false},
		{"postgres://u@h/db?x-migrations-table=schema_migrations", "", true},
		{"postgres://u@h/db?x-migrations-table=emma_schema_migrations", "", true},
	}
	for _, tt := range tests {
		got, err := data.MigrationURL(tt.in)
		if tt.wantErr {
			if !errors.Is(err, data.ErrMigrationsTable) {
				t.Errorf("%s: err = %v", tt.in, err)
			}
			continue
		}
		if err != nil || !strings.Contains(got, tt.want) {
			t.Errorf("%s: %q, %v", tt.in, got, err)
		}
	}
}

// scratchSchema creates an empty schema and returns a DB_URL that targets it.
func scratchSchema(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	dbURL := os.Getenv("DB_URL")
	if dbURL == "" {
		t.Skip("DB_URL not set")
	}
	var b [4]byte
	_, _ = rand.Read(b[:])
	schema := "go_migtest_" + hex.EncodeToString(b[:])
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE") })
	u, err := url.Parse(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return pool, schema + "|" + u.String()
}

func columns(t *testing.T, pool *pgxpool.Pool, schema string) map[string]map[string]bool {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		"SELECT table_name, column_name FROM information_schema.columns WHERE table_schema = $1", schema)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]map[string]bool{}
	for rows.Next() {
		var table, col string
		if err := rows.Scan(&table, &col); err != nil {
			t.Fatal(err)
		}
		if out[table] == nil {
			out[table] = map[string]bool{}
		}
		out[table][col] = true
	}
	return out
}

// fixtureAssociations maps fixture association keys to foreign-key columns.
var fixtureAssociations = map[string]string{"org": "org_id", "user": "user_id", "manifest": "manifest_id"}

// fixtureJoinTables maps HABTM fixture keys to join tables.
var fixtureJoinTables = map[string]string{"search_calls": "search_calls_results"}

// unusedTables must never be created (definition section 2).
var unusedTables = []string{
	"artifacts", "titles", "editions", "periodicals", "reading_lists", "members",
	"artifacts_editions", "artifacts_titles", "editions_periodicals", "editions_reading_lists",
	"members_reading_lists", "reading_lists_titles", "roles", "users_roles", "entries", "phases",
	"actions", "active_storage_attachments", "active_storage_blobs", "active_storage_variant_records",
	"action_text_rich_texts", "action_mailbox_inbound_emails", "schema_migrations",
	"good_jobs", "good_job_batches", "good_job_executions", "good_job_processes", "good_job_settings",
}

var reERB = regexp.MustCompile(`<%=?[^%]*%>`)

// TestMigrations runs all migrations on a scratch schema and checks exit
// criteria 12 and 13: versions are recorded in go_schema_migrations (never
// schema_migrations), every table/column written by test/fixtures/*.yml
// exists, and no unused table is created. It then rolls everything back.
func TestMigrations(t *testing.T) {
	pool, combined := scratchSchema(t)
	schema, dbURL, _ := strings.Cut(combined, "|")

	from, to, dirty, err := data.RunMigrations("../../migrations", dbURL)
	if err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}
	if from != 0 || to == 0 || dirty {
		t.Fatalf("from %d to %d dirty %v", from, to, dirty)
	}
	cols := columns(t, pool, schema)
	if cols[data.MigrationsTable] == nil {
		t.Error("go_schema_migrations not created")
	}
	for _, tbl := range unusedTables {
		if cols[tbl] != nil {
			t.Errorf("table %s must not exist", tbl)
		}
	}
	for _, c := range []string{"ids_school_id", "ids_library_id"} {
		if !cols["orgs"][c] {
			t.Errorf("orgs.%s missing", c)
		}
	}
	for _, c := range []string{"token", "data", "expiry"} {
		if !cols["sessions"][c] {
			t.Errorf("sessions.%s missing", c)
		}
	}
	if cols["river_job"] == nil {
		t.Error("River tables missing")
	}

	files, err := filepath.Glob("../../../test/fixtures/*.yml")
	if err != nil || len(files) == 0 {
		t.Fatalf("fixtures: %v %v", files, err)
	}
	for _, f := range files {
		table := strings.TrimSuffix(filepath.Base(f), ".yml")
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var fixtures map[string]map[string]any
		if err := yaml.Unmarshal([]byte(reERB.ReplaceAllString(string(src), "x")), &fixtures); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if cols[table] == nil {
			t.Errorf("fixture table %s missing", table)
			continue
		}
		for name, row := range fixtures {
			for key := range row {
				if key == "<<" {
					continue
				}
				if jt, ok := fixtureJoinTables[key]; ok {
					if cols[jt] == nil {
						t.Errorf("%s.%s: join table %s missing", table, name, jt)
					}
					continue
				}
				col := key
				if fk, ok := fixtureAssociations[key]; ok {
					col = fk
				}
				if !cols[table][col] {
					t.Errorf("%s.%s: column %s missing", table, name, col)
				}
			}
		}
	}

	if err := data.RollbackMigrations("../../migrations", dbURL); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	cols = columns(t, pool, schema)
	for tbl := range cols {
		if tbl != data.MigrationsTable {
			t.Errorf("table %s left after rollback", tbl)
		}
	}
}
