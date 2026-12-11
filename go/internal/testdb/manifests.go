package testdb

import (
	"context"
	"crypto/sha1" //nolint:gosec // UUID v5 is defined with SHA-1
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/idsproject/emma/internal/data"
)

// oidNamespace is Digest::UUID::OID_NAMESPACE (RFC 4122).
var oidNamespace = [16]byte{0x6b, 0xa7, 0xb8, 0x12, 0x9d, 0xad, 0x11, 0xd1, 0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc8}

// IdentifyUUID is ActiveRecord::FixtureSet.identify(label, :uuid): the
// version 5 UUID of the label in the OID namespace.
func IdentifyUUID(label string) string {
	h := sha1.New() //nolint:gosec // UUID v5
	h.Write(oidNamespace[:])
	h.Write([]byte(label))
	b := h.Sum(nil)[:16]
	b[6] = (b[6] & 0x0f) | 0x50
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// erbNowPlusMinute is the ERB value of manifest_items.yml complete_example.
const erbNowPlusMinute = "<%= Time.now + 1.minute %>"

// loadManifests inserts manifests.yml, manifest_items.yml and
// job_results.yml (association labels resolved; the ERB last_saved value
// is the load time plus one minute, truncated to seconds as the ERB
// string is).
func loadManifests(t *testing.T, pool *pgxpool.Pool, now time.Time) {
	t.Helper()
	ctx := context.Background()
	manifests := readFixtures(t, "manifests.yml")
	for _, label := range labels(manifests) {
		m := manifests[label]
		var user any
		if v, ok := m["user"].(string); ok {
			user = Identify(v)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO manifests (id, name, user_id, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$4)`, IdentifyUUID(label), str(m["name"]), user, now); err != nil {
			t.Fatalf("manifest %s: %v", label, err)
		}
	}
	items := readFixtures(t, "manifest_items.yml")
	nodes := fixtureNodes(t, "manifest_items.yml")
	for _, label := range labels(items) {
		it := items[label]
		cols := []string{"id", "created_at", "updated_at"}
		vals := []any{Identify(label), now, now}
		for k, v := range it {
			col := k
			if k == "manifest" {
				col, v = "manifest_id", IdentifyUUID(fmt.Sprint(v))
			}
			kind, ok := data.ItemColumnKind(col)
			if !ok {
				t.Fatalf("manifest item %s: unknown column %s", label, col)
			}
			switch kind {
			case data.KindJSON:
				v = nodeJSON(mappingValue(nodes[label], k))
			case data.KindStrings:
				var l []string
				if list, isList := v.([]any); isList {
					for _, e := range list {
						l = append(l, fmt.Sprint(e))
					}
				}
				v = l
			case data.KindBool, data.KindInt:
			case data.KindTime:
				if v == erbNowPlusMinute {
					v = now.Add(time.Minute).Truncate(time.Second)
				}
			default:
				if v != nil {
					v = fmt.Sprint(v)
				}
			}
			cols = append(cols, `"`+col+`"`)
			vals = append(vals, v)
		}
		ph := make([]string, len(vals))
		for i := range vals {
			ph[i] = "$" + strconv.Itoa(i+1)
		}
		sql := "INSERT INTO manifest_items (" + strings.Join(cols, ", ") + ") VALUES (" + strings.Join(ph, ", ") + ")"
		if _, err := pool.Exec(ctx, sql, vals...); err != nil {
			t.Fatalf("manifest item %s: %v", label, err)
		}
	}
	jobs := fixtureNodes(t, "job_results.yml")
	for _, label := range fileOrder(t, "job_results.yml") {
		cols := make([]any, 3)
		for j, name := range []string{"output", "error", "diagnostic"} {
			if v := mappingValue(jobs[label], name); v != nil && v.Tag != "!!null" {
				cols[j] = nodeJSON(v)
			}
		}
		if _, err := pool.Exec(ctx, `INSERT INTO job_results (id, output, error, diagnostic, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$5,$5)`, Identify(label), cols[0], cols[1], cols[2], now); err != nil {
			t.Fatalf("job result %s: %v", label, err)
		}
	}
}
