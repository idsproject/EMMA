package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/idsproject/emma/app"
	"github.com/idsproject/emma/internal/jobs"
	"github.com/idsproject/emma/internal/services/submission"
)

// cableConn is a test ActionCable client.
type cableConn struct {
	t  *testing.T
	ws *websocket.Conn
}

func dialCable(t *testing.T, srv *httptest.Server, c *client, origin string) (*cableConn, *http.Response, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	hdr := http.Header{}
	if origin != "" {
		hdr.Set("Origin", origin)
	}
	var hc *http.Client
	if c != nil {
		hc = &http.Client{Jar: c.http.Jar}
	}
	ws, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/cable",
		&websocket.DialOptions{HTTPClient: hc, HTTPHeader: hdr, Subprotocols: []string{"actioncable-v1-json"}})
	if err != nil {
		return nil, resp, err
	}
	cc := &cableConn{t: t, ws: ws}
	t.Cleanup(func() { _ = ws.CloseNow() })
	return cc, resp, nil
}

func (cc *cableConn) send(v any) {
	cc.t.Helper()
	b, _ := json.Marshal(v)
	if err := cc.ws.Write(context.Background(), websocket.MessageText, b); err != nil {
		cc.t.Fatal(err)
	}
}

// next reads the next frame other than a ping (nil on timeout).
func (cc *cableConn) next(timeout time.Duration) map[string]any {
	cc.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	for {
		_, b, err := cc.ws.Read(ctx)
		if err != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return nil
			}
			cc.t.Fatalf("read: %v", err)
		}
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		if m["type"] == "ping" {
			continue
		}
		return m
	}
}

func identifier(channel, stream string) string {
	b, _ := json.Marshal(map[string]string{"channel": channel, "stream_id": stream})
	return string(b)
}

func (cc *cableConn) subscribe(id string) string {
	cc.t.Helper()
	cc.send(map[string]string{"command": "subscribe", "identifier": id})
	m := cc.next(5 * time.Second)
	if m == nil {
		cc.t.Fatal("no subscription answer")
	}
	s, _ := m["type"].(string)
	return s
}

func (cc *cableConn) perform(id string, data map[string]any) {
	b, _ := json.Marshal(data)
	cc.send(map[string]string{"command": "message", "identifier": id, "data": string(b)})
}

// cableServer is an upload server with the job queue and cable listener
// running and the lookup services pointed at a stub.
func cableServer(t *testing.T, env ...string) (*httptest.Server, *app.Application, *fakeIngest) {
	t.Helper()
	srv, a, fi := uploadServer(t, append([]string{"WORLDCAT_ENABLED=true", "GOOGLE_ENABLED=true"}, env...)...)
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/sru"):
			_, _ = w.Write([]byte(`<searchRetrieveResponse><records><record><recordData><oclcdcs><title>The Raven</title>` +
				`<creator>Poe, Edgar Allan</creator><identifier>9780306406157</identifier><date>1845</date></oclcdcs></recordData></record></records></searchRetrieveResponse>`))
		default:
			_, _ = w.Write([]byte(`{"items":[{"volumeInfo":{"title":"The Raven","authors":["Edgar Allan Poe"],` +
				`"industryIdentifiers":[{"type":"ISBN_13","identifier":"9780306406157"}]}}]}`))
		}
	}))
	t.Cleanup(stub.Close)
	for _, s := range a.Manifests.Bulk.Lookup.Services {
		s.Endpoint, s.HTTP = stub.URL, stub.Client()
	}
	ctx, cancel := context.WithCancel(context.Background())
	if err := a.StartBackground(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		stop, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		_ = a.River.Stop(stop)
	})
	return srv, a, fi
}

// TestCableProtocol checks the ActionCable handshake: welcome, an
// unauthenticated connection refused, a foreign origin refused,
// subscriptions confirmed or rejected.
func TestCableProtocol(t *testing.T) {
	srv, _, _ := cableServer(t)
	if _, resp, err := dialCable(t, srv, nil, "https://evil.example.com"); err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Errorf("foreign origin: %v %v", resp, err)
	}
	anon, _, err := dialCable(t, srv, newClient(t, srv), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if m := anon.next(3 * time.Second); m["type"] != "disconnect" || m["reason"] != "unauthorized" {
		t.Errorf("anonymous: %v", m)
	}
	guest := newClient(t, srv)
	guest.signInAs(fixtureUsers["test_guest_1"])
	gc, _, err := dialCable(t, srv, guest, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if m := gc.next(3 * time.Second); m["type"] != "welcome" {
		t.Fatalf("welcome: %v", m)
	}
	if s := gc.subscribe(identifier("LookupChannel", "abc123")); s != "reject_subscription" {
		t.Errorf("guest subscription: %s", s)
	}
	dso := newClient(t, srv)
	dso.signInAs(fixtureUsers["test_dso_1"])
	dc, _, err := dialCable(t, srv, dso, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	dc.next(3 * time.Second)
	if s := dc.subscribe(identifier("LookupChannel", "abc123")); s != "confirm_subscription" {
		t.Errorf("dso subscription: %s", s)
	}
	if s := dc.subscribe(identifier("NoSuchChannel", "abc123")); s != "reject_subscription" {
		t.Errorf("unknown channel: %s", s)
	}
}

// TestCableLookupOwnerOnly runs a lookup over the cable: the requester
// receives STARTING, the worker results and COMPLETE with the blend; a
// user of another organization subscribed to the same stream receives
// nothing, and only the requester gets the stored job result.
func TestCableLookupOwnerOnly(t *testing.T) {
	srv, _, _ := cableServer(t)
	owner := newClient(t, srv)
	owner.signInAs(fixtureUsers["test_dso_1"])
	other := newClient(t, srv)
	other.signInAs("test_dso_2@two_university.edu")
	oc, _, err := dialCable(t, srv, owner, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	xc, _, err := dialCable(t, srv, other, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	oc.next(3 * time.Second)
	xc.next(3 * time.Second)
	id := identifier("LookupChannel", "f00d42")
	if oc.subscribe(id) != "confirm_subscription" || xc.subscribe(id) != "confirm_subscription" {
		t.Fatal("subscriptions not confirmed")
	}
	oc.perform(id, map[string]any{"action": "lookup_request", "ids": []string{"isbn:9780306406157"}, "query": []string{}, "limit": []string{}})
	var statuses []string
	var final map[string]any
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) && final == nil {
		m := oc.next(15 * time.Second)
		if m == nil {
			break
		}
		msg, _ := m["message"].(map[string]any)
		st, _ := msg["status"].(string)
		statuses = append(statuses, st)
		if st == "COMPLETE" || st == "TIMEOUT" {
			final = msg
		}
	}
	if len(statuses) < 3 || statuses[0] != "STARTING" || final == nil || final["status"] != "COMPLETE" {
		t.Fatalf("statuses %v", statuses)
	}
	b, _ := json.Marshal(final["data"])
	if !strings.Contains(string(b), `"dc_title":["The Raven"]`) {
		t.Errorf("blend %s", b)
	}
	if m := xc.next(2 * time.Second); m != nil {
		t.Errorf("other user received %v", m)
	}
	job, _ := final["job_id"].(string)
	if s, _, body, _ := owner.do(http.MethodGet, "/tool/get_job_result/"+job+"/data", nil, "Accept", "application/json"); s != http.StatusOK || !strings.Contains(body, `"blend"`) {
		t.Errorf("owner job result: %d %.200s", s, body)
	}
	if s, _, _, _ := other.do(http.MethodGet, "/tool/get_job_result/"+job, nil, "Accept", "application/json"); s != http.StatusNotFound {
		t.Errorf("other user job result: %d", s)
	}
	if s, _, _, _ := other.do(http.MethodGet, "/manifest/get_job_result/"+job, nil, "Accept", "application/json"); s != http.StatusNotFound {
		t.Errorf("other user manifest job result: %d", s)
	}
}

// submissionManifest creates a saved manifest of imported items with
// uploaded files for the owner and returns its id and item ids.
func submissionManifest(t *testing.T, c *client) (string, []string) {
	t.Helper()
	tok := c.token()
	xhr := []string{"X-CSRF-Token", tok, "X-Requested-With", "XMLHttpRequest", "Accept", "application/json", "Content-Type", "application/x-www-form-urlencoded"}
	_, _, body, _ := c.raw(http.MethodPost, "/manifest/create", strings.NewReader("name=Submission+test"), xhr...)
	var mf map[string]any
	_ = json.Unmarshal([]byte(body), &mf)
	m, _ := mf["id"].(string)
	data, err := os.ReadFile("../../test/fixtures/files/import.json")
	if err != nil {
		t.Fatal(err)
	}
	mp, ct := multipartBody(t, [][2]string{{"data", string(data)}, {"type", "json"}, {"row", "1"}, {"delta", "0"}})
	if s, _, body, _ := c.raw(http.MethodPost, "/manifest_item/bulk/create/"+m, mp, "X-CSRF-Token", tok, "X-Requested-With", "XMLHttpRequest", "Accept", "text/html", "Content-Type", ct); s != http.StatusOK {
		t.Fatalf("import: %d %s", s, body)
	}
	ids := itemIDs(t, c, m)
	epub, err := os.ReadFile("../../test/fixtures/files/pg2148.epub")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		mp, ct = multipartBody(t, [][2]string{{"id", id}}, "file", "pg2148.epub", string(epub))
		if s, _, body, _ := c.raw(http.MethodPost, "/manifest_item/upload", mp, "X-CSRF-Token", tok, "X-Requested-With", "XMLHttpRequest", "Accept", "*/*", "Content-Type", ct); s != http.StatusOK {
			t.Fatalf("upload %s: %d %s", id, s, body)
		}
	}
	if s, _, body, _ := c.raw(http.MethodPost, "/manifest/save/"+m, nil, xhr...); s != http.StatusOK {
		t.Fatalf("save: %d %s", s, body)
	}
	return m, ids
}

// TestCableSubmission submits a manifest over the cable: STARTING, the
// four STEP messages, DONE and COMPLETE reach the owner; the items are
// indexed (PUT /records) and become completed EMMA entries.
func TestCableSubmission(t *testing.T) {
	srv, _, fi := cableServer(t)
	owner := newClient(t, srv)
	owner.signInAs(fixtureUsers["test_dso_1"])
	m, ids := submissionManifest(t, owner)
	oc, _, err := dialCable(t, srv, owner, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	oc.next(3 * time.Second)
	id := identifier("SubmitChannel", "5ab001")
	if oc.subscribe(id) != "confirm_subscription" {
		t.Fatal("not confirmed")
	}
	oc.perform(id, map[string]any{"action": "submission_request", "manifest_id": m, "items": ids})
	var seq []string
	for {
		msg := oc.next(30 * time.Second)
		if msg == nil {
			break
		}
		body, _ := msg["message"].(map[string]any)
		st, _ := body["status"].(string)
		if step, _ := body["step"].(string); step != "" {
			st += ":" + step
		}
		seq = append(seq, st)
		if st == "COMPLETE" {
			break
		}
		if st == "DONE" {
			res, _ := json.Marshal(body["data"])
			if !strings.Contains(string(res), `"failure":{}`) {
				t.Errorf("DONE data %s", res)
			}
		}
	}
	want := "STARTING STEP:cache STEP:promote STEP:index STEP:entry DONE COMPLETE"
	if strings.Join(seq, " ") != want {
		t.Errorf("messages %v; want %s", seq, want)
	}
	puts := 0
	for _, r := range fi.all() {
		if strings.HasPrefix(r, "PUT /records") {
			puts++
		}
	}
	if puts != 1 {
		t.Errorf("index requests %v", fi.all())
	}
	_, _, list, _ := owner.do(http.MethodGet, "/upload/list_own.json", nil, "Accept", "*/*")
	_, _, items, _ := owner.do(http.MethodGet, "/manifest_item/"+m+".json", nil, "Accept", "*/*")
	var v struct {
		Items struct {
			List []struct {
				SID        string  `json:"submission_id"`
				LastSubmit *string `json:"last_submit"`
			} `json:"list"`
		} `json:"items"`
	}
	_ = json.Unmarshal([]byte(items), &v)
	for _, it := range v.Items.List {
		if it.SID == "" || it.LastSubmit == nil || !strings.Contains(list, it.SID) {
			t.Errorf("item %+v not submitted (uploads %.300s)", it, list)
		}
	}
}

// TestSubmitJobRetrySafe runs the same SubmitJob worker twice (as a River
// retry would): the items keep their submission ids, the second run
// re-indexes (an upsert) and reuses the EMMA entries instead of creating
// new ones.
func TestSubmitJobRetrySafe(t *testing.T) {
	srv, a, fi := uploadServer(t)
	owner := newClient(t, srv)
	owner.signInAs(fixtureUsers["test_dso_1"])
	m, ids := submissionManifest(t, owner)
	var items []int64
	for _, id := range ids {
		n, _ := strconv.ParseInt(id, 10, 64)
		items = append(items, n)
	}
	w := &jobs.SubmitWorker{Deps: a.Manifests.Bulk}
	sids := func() []string {
		var out []string
		for _, id := range items {
			it, err := a.Models.ManifestItems.Get(context.Background(), id)
			if err != nil || it.SubmissionID == nil {
				t.Fatalf("item %d: %v", id, err)
			}
			out = append(out, *it.SubmissionID)
		}
		return out
	}
	uploads := func() int {
		n := 0
		for _, sid := range sids() {
			var c int
			if err := a.Models.DB.QueryRow(context.Background(), "SELECT count(*) FROM uploads WHERE submission_id = $1", sid).Scan(&c); err != nil {
				t.Fatal(err)
			}
			n += c
		}
		return n
	}
	for attempt := 1; attempt <= 2; attempt++ {
		job := &river.Job[jobs.SubmitArgs]{
			JobRow: &rivertype.JobRow{Attempt: attempt, MaxAttempts: jobs.SubmitMaxAttempts},
			Args:   jobs.SubmitArgs{JobID: jobs.NewJobID(), BatchID: jobs.NewJobID(), ManifestID: m, Items: items, Stream: "submission_request_x", UserID: 1},
		}
		if err := w.Work(context.Background(), job); err != nil {
			t.Fatalf("attempt %d: %v", attempt, err)
		}
		if attempt == 1 {
			first := sids()
			defer func() {
				if got := sids(); strings.Join(got, ",") != strings.Join(first, ",") {
					t.Errorf("submission ids changed: %v -> %v", first, got)
				}
			}()
		}
		if n := uploads(); n != len(items) {
			t.Errorf("attempt %d: %d uploads for %d items", attempt, n, len(items))
		}
	}
	puts := 0
	for _, r := range fi.all() {
		if strings.HasPrefix(r, "PUT /records") {
			puts++
		}
	}
	if puts != 2 {
		t.Errorf("index PUTs %d", puts)
	}
}

// TestSubmitEntryFailureUnindexes checks the rollback of an item whose
// EMMA entry cannot be created after it was indexed: it is removed from the
// index again (POST /recordDeletes) and reported as failed.
func TestSubmitEntryFailureUnindexes(t *testing.T) {
	srv, a, fi := uploadServer(t)
	owner := newClient(t, srv)
	owner.signInAs(fixtureUsers["test_dso_1"])
	m, ids := submissionManifest(t, owner)
	n, _ := strconv.ParseInt(ids[0], 10, 64)
	ctx := context.Background()
	if _, err := a.Models.DB.Exec(ctx, "ALTER TABLE uploads RENAME TO uploads_unavailable"); err != nil {
		t.Fatal(err)
	}
	res, err := a.Manifests.Bulk.Submission.Process(ctx, submission.Request{ManifestID: m, Items: []int64{n}}, nil)
	if _, rerr := a.Models.DB.Exec(ctx, "ALTER TABLE uploads_unavailable RENAME TO uploads"); rerr != nil {
		t.Fatal(rerr)
	}
	if err != nil {
		t.Fatal(err)
	}
	if _, failed := res.Failure[n]; !failed || len(res.Success) != 0 {
		t.Errorf("result %+v", res)
	}
	deletes := 0
	for _, r := range fi.all() {
		if strings.HasPrefix(r, "POST /recordDeletes") {
			deletes++
		}
	}
	if deletes != 1 {
		t.Errorf("index requests %v", fi.all())
	}
}
