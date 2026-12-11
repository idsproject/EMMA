// Package testdb provides PostgreSQL scratch schemas loaded with the Rails
// test fixtures (test/fixtures/users.yml, orgs.yml, enrollments.yml,
// search_calls.yml, uploads.yml, manifests.yml, manifest_items.yml and
// job_results.yml) for Go tests.
//
// Tests that use it are skipped when DB_URL is not set.
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"gopkg.in/yaml.v3"

	"github.com/idsproject/emma/internal/data"
)

// Identify is ActiveRecord::FixtureSet.identify: the record id Rails gives
// a fixture label.
func Identify(label string) int64 {
	return int64(crc32.ChecksumIEEE([]byte(label)) % (1<<30 - 1))
}

// root returns the go/ module directory.
func root(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

// Open creates a scratch schema with the EMMA migrations applied and the
// user/org fixtures loaded; it returns a pool whose connections use it.
func Open(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dbURL := os.Getenv("DB_URL")
	if dbURL == "" {
		t.Skip("DB_URL not set")
	}
	var b [4]byte
	_, _ = rand.Read(b[:])
	schema := "go_s2test_" + hex.EncodeToString(b[:])
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE") })
	u, err := url.Parse(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	if _, _, _, err := data.RunMigrations(filepath.Join(root(t), "migrations"), u.String()); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	LoadFixtures(t, pool)
	return pool
}

func readFixtures(t *testing.T, name string) map[string]map[string]any {
	t.Helper()
	path := filepath.Join(root(t), "..", "test", "fixtures", name)
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]any{}
	if err := yaml.Unmarshal(src, &out); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return out
}

func str(v any) any {
	if v == nil {
		return nil
	}
	return fmt.Sprint(v)
}

func ts(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case time.Time:
		return x.UTC()
	case string:
		if t, err := time.Parse("2006-01-02 15:04:05", x); err == nil {
			return t
		}
	}
	return nil
}

func labels(m map[string]map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// LoadFixtures inserts the orgs and users fixtures the way the Rails test
// runner does (label-derived ids; association labels resolved; array
// elements that are labels become NULL).
func LoadFixtures(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	orgs := readFixtures(t, "orgs.yml")
	for _, label := range labels(orgs) {
		o := orgs[label]
		var domains []*string
		if list, ok := o["ip_domain"].([]any); ok {
			for _, d := range list {
				s := fmt.Sprint(d)
				domains = append(domains, &s)
			}
		}
		contact := []*int64{}
		if list, ok := o["contact"].([]any); ok {
			for range list {
				contact = append(contact, nil)
			}
		}
		if _, err := pool.Exec(ctx, `INSERT INTO orgs (id, short_name, long_name, ip_domain, provider, contact,
			start_date, status, status_date, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$10)`,
			Identify(label), str(o["short_name"]), str(o["long_name"]), domains, str(o["provider"]), contact,
			ts(o["start_date"]), str(o["status"]), ts(o["status_date"]), now); err != nil {
			t.Fatalf("org %s: %v", label, err)
		}
	}
	users := readFixtures(t, "users.yml")
	for _, label := range labels(users) {
		u := users[label]
		var orgID any
		if v, ok := u["org"].(string); ok {
			orgID = Identify(v)
		}
		if v, ok := u["org_id"]; ok {
			orgID = v
		}
		if _, err := pool.Exec(ctx, `INSERT INTO users (id, email, first_name, last_name, phone, address,
			org_id, role, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$9)`,
			Identify(label), str(u["email"]), str(u["first_name"]), str(u["last_name"]), str(u["phone"]),
			str(u["address"]), orgID, str(u["role"]), now); err != nil {
			t.Fatalf("user %s: %v", label, err)
		}
	}
	if _, err := pool.Exec(ctx, "SELECT setval(pg_get_serial_sequence('users','id'), 2000000000)"); err != nil {
		t.Fatal(err)
	}
	enrollments := readFixtures(t, "enrollments.yml")
	for i, label := range fileOrder(t, "enrollments.yml") {
		// Rows are inserted in file order, as the Rails fixture loader
		// does; created_at grows with it so that the implicit order of the
		// model (created_at) is the file order.
		created := now.Add(time.Duration(i) * time.Microsecond)
		e := enrollments[label]
		var domains []*string
		if list, ok := e["ip_domain"].([]any); ok {
			for _, d := range list {
				s := fmt.Sprint(d)
				domains = append(domains, &s)
			}
		}
		var users []byte
		if v, ok := e["org_users"]; ok && v != nil {
			b, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			users = b
		}
		if _, err := pool.Exec(ctx, `INSERT INTO enrollments (id, short_name, long_name, ip_domain, org_users,
			request_notes, admin_notes, created_at, updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$8)`,
			Identify(label), str(e["short_name"]), str(e["long_name"]), domains, users,
			str(e["request_notes"]), str(e["admin_notes"]), created); err != nil {
			t.Fatalf("enrollment %s: %v", label, err)
		}
	}
	calls := fixtureNodes(t, "search_calls.yml")
	for i, label := range fileOrder(t, "search_calls.yml") {
		created := now.Add(time.Duration(i) * time.Microsecond)
		cols := make([][]byte, 5)
		for j, name := range []string{"query", "filter", "sort", "page", "result"} {
			// JSON columns keep the key order of the fixture file.
			if v := mappingValue(calls[label], name); v != nil {
				cols[j] = nodeJSON(v)
			}
		}
		if _, err := pool.Exec(ctx, `INSERT INTO search_calls (id, query, filter, sort, page, result, created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`, Identify(label), cols[0], cols[1], cols[2], cols[3], cols[4], created); err != nil {
			t.Fatalf("search call %s: %v", label, err)
		}
	}
	loadUploads(t, pool, now)
	loadManifests(t, pool, now)
	for _, table := range []string{"orgs", "enrollments", "search_calls", "uploads", "manifest_items", "job_results"} {
		if _, err := pool.Exec(ctx, "SELECT setval(pg_get_serial_sequence('"+table+"','id'), 2000000000)"); err != nil {
			t.Fatal(err)
		}
	}
}

// SetPassword gives a fixture user a bcrypt password (cost 4 for speed).
func SetPassword(t *testing.T, pool *pgxpool.Pool, email, hash string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), "UPDATE users SET encrypted_password = $2 WHERE email = $1", email, hash); err != nil {
		t.Fatal(err)
	}
}

// fileOrder returns the fixture labels of a file in file order.
func fileOrder(t *testing.T, name string) []string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(root(t), "..", "test", "fixtures", name))
	if err != nil {
		t.Fatal(err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(src, &doc); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var out []string
	if len(doc.Content) > 0 {
		m := doc.Content[0]
		for i := 0; i+1 < len(m.Content); i += 2 {
			out = append(out, m.Content[i].Value)
		}
	}
	return out
}

// fixtureNodes returns the YAML node of each fixture of a file.
func fixtureNodes(t *testing.T, name string) map[string]*yaml.Node {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(root(t), "..", "test", "fixtures", name))
	if err != nil {
		t.Fatal(err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(src, &doc); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	out := map[string]*yaml.Node{}
	if len(doc.Content) > 0 {
		m := doc.Content[0]
		for i := 0; i+1 < len(m.Content); i += 2 {
			out[m.Content[i].Value] = m.Content[i+1]
		}
	}
	return out
}

func resolve(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

// mappingValue returns the value of key in a mapping (merge keys followed).
func mappingValue(n *yaml.Node, key string) *yaml.Node {
	n = resolve(n)
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	var found *yaml.Node
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Tag == "!!merge" {
			if mv := mappingValue(v, key); mv != nil && found == nil {
				found = mv
			}
			continue
		}
		if k.Value == key {
			found = v
		}
	}
	return found
}

// nodeJSON encodes a YAML node as JSON with mapping keys in file order.
func nodeJSON(n *yaml.Node) []byte {
	n = resolve(n)
	var b strings.Builder
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		n = resolve(n)
		switch n.Kind {
		case yaml.MappingNode:
			b.WriteByte('{')
			for i := 0; i+1 < len(n.Content); i += 2 {
				if i > 0 {
					b.WriteByte(',')
				}
				k, _ := json.Marshal(n.Content[i].Value)
				b.Write(k)
				b.WriteByte(':')
				walk(n.Content[i+1])
			}
			b.WriteByte('}')
		case yaml.SequenceNode:
			b.WriteByte('[')
			for i, c := range n.Content {
				if i > 0 {
					b.WriteByte(',')
				}
				walk(c)
			}
			b.WriteByte(']')
		default:
			var v any
			if err := n.Decode(&v); err != nil {
				v = n.Value
			}
			e, _ := json.Marshal(v)
			b.Write(e)
		}
	}
	walk(n)
	return []byte(b.String())
}

// uploadEmmaData is the emma_data of the EMMA_WITH_DATA fixture (the ERB
// hash#to_json of test/fixtures/uploads.yml with TITLE_PREFIX "RWL").
const uploadEmmaData = `{"dc_creator":["Edgar Allan Poe"],"dc_format":"epub","dc_language":["arm"],` +
	`"dc_rights":"creativeCommons","dc_subject":["Short stories","Fantasy fiction","Horror tales, American",` +
	`"American fiction -- 19th century"],"dc_title":"RWL - The Works of Edgar Allan Poe — Volume 2",` +
	`"dc_type":"movingImage","emma_repository":"emma","rem_comments":"FAKE - do not use","rem_complete":true,` +
	`"rem_status":"bornAccessible"}`

// uploadFileData is the file_data of the EMMA_COMPLETED fixture.
const uploadFileData = `{"id":"e26602a61f196d2a022e9399af04619c.epub","storage":"store","metadata":{"filename":"pg2148.epub","size":249387,"mime_type":"application/epub+zip"}}`

// UploadFixtureSIDs are the submission ids given to the uploads fixtures.
var UploadFixtureSIDs = map[string]string{
	"emma_blank": "u6b19a068q04", "emma_with_data": "u6b19a068h05", "emma_completed": "u6b19a068x06",
	"example": "u6b19a068p07", "edit_example": "u6b19a068q08", "delete_example": "u6b19a068n09",
}

// loadUploads inserts test/fixtures/uploads.yml (the ERB values emulated:
// fixed submission ids, the emma_data and file_data JSON above) in file
// order with the same timestamps, as the Rails fixture loader does.
func loadUploads(t *testing.T, pool *pgxpool.Pool, now time.Time) {
	t.Helper()
	user := Identify("test_dso_1")
	type row struct {
		label      string
		emma, file bool
		completed  bool
	}
	rows := []row{
		{"emma_blank", false, false, false},
		{"emma_with_data", true, false, false},
		{"emma_completed", true, true, true},
		{"example", true, false, false},
		{"edit_example", true, true, true},
		{"delete_example", true, true, true},
	}
	for _, r := range rows {
		var emma, file, fmtv, ext, state, phase any
		if r.emma {
			emma = uploadEmmaData
		}
		if r.file {
			file = uploadFileData
		}
		if r.completed {
			fmtv, ext, state, phase = "epub", "epub", "completed", "create"
		}
		if _, err := pool.Exec(context.Background(), `INSERT INTO uploads (id, user_id, repository, submission_id,
			emma_data, file_data, fmt, ext, state, phase, created_at, updated_at)
			VALUES ($1,$2,'emma',$3,$4,$5,$6,$7,$8,$9,$10,$10)`,
			Identify(r.label), user, UploadFixtureSIDs[r.label], emma, file, fmtv, ext, state, phase, now); err != nil {
			t.Fatalf("upload %s: %v", r.label, err)
		}
	}
}
