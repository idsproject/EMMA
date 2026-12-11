package jobs

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"

	"github.com/idsproject/emma/internal/cable"
	"github.com/idsproject/emma/internal/data"
	rec "github.com/idsproject/emma/internal/records/search"
	"github.com/idsproject/emma/internal/services/lookup"
	"github.com/idsproject/emma/internal/services/submission"
)

// Queue names (ApplicationJob::Properties: "normal" is the default queue;
// SubmitJob has queue_name_prefix "submit").
const (
	NormalQueue = "normal"
	SubmitQueue = "submit_normal"
)

// Attempts: Rails retried only ActiveRecord::ConnectionTimeoutError, so a
// lookup is tried once; submission workers are retry-safe and get three
// attempts.
const (
	LookupMaxAttempts = 1
	SubmitMaxAttempts = 3
)

// Channel stream bases (LookupChannel / SubmitChannel DEFAULT_ACTION).
const (
	LookupStream = "lookup_request"
	SubmitStream = "submission_request"
)

// Data URL bases (data_url_base_path).
const (
	LookupResultPath = "/tool/get_job_result/"
	SubmitResultPath = "/manifest/get_job_result/"
)

// payloadLimit is the size at which a message carries a data_url instead
// of its data (MAX_PAYLOAD_SIZE less the notification envelope).
const payloadLimit = cable.MaxPayloadSize - 200

// BulkDeps are the dependencies of the lookup and submission jobs; the
// fields are set after the River client is created.
type BulkDeps struct {
	Client     *river.Client[pgx.Tx]
	Broadcast  cable.Broadcaster
	Lookup     *lookup.Registry
	Submission *submission.Service
	Results    data.JobResultModel
	Logger     *slog.Logger
	// Batch is the submission batch size (DEF_BATCH).
	Batch int
	// LookupTimeout is the whole-lookup deadline (DEFAULT_TIMEOUT).
	LookupTimeout time.Duration
	// Poll is the waiter polling interval.
	Poll time.Duration
}

// NewJobID returns a random UUID (the ActiveJob job_id).
func NewJobID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func uuidOf(s string) pgtype.UUID {
	u, _ := data.ParseUUID(s)
	return u
}

// timeJSON is the Time#to_json form of a message timestamp.
func timeJSON(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// compact is ApplicationCable::Response#to_h (nil keys dropped).
func compact(m *rec.Map) *rec.Map {
	out := rec.NewMap()
	for _, k := range m.Keys() {
		if v, _ := m.Get(k); v != nil {
			out.Set(k, v)
		}
	}
	return out
}

// sendMessage broadcasts a message, replacing data with a data_url when the
// message is too large (convert_to_data_url!).
func (d *BulkDeps) sendMessage(ctx context.Context, stream string, user int64, msg *rec.Map, base string) {
	msg = compact(msg)
	if b, _ := json.Marshal(msg); len(b) >= payloadLimit {
		if jid, _ := msg.Get("job_id"); jid != nil {
			out := rec.NewMap()
			for _, k := range msg.Keys() {
				v, _ := msg.Get(k)
				if k == "data" {
					continue
				}
				out.Set(k, v)
				if k == "class" {
					out.Set("data_url", base+fmt.Sprint(jid)+"/data")
				}
			}
			msg = out
		}
	}
	if d.Broadcast == nil {
		return
	}
	if err := d.Broadcast.Broadcast(ctx, stream, user, msg); err != nil && d.Logger != nil {
		d.Logger.Warn("job broadcast failed", "stream", stream, "err", err)
	}
}

// ===========================================================================
// LookupJob
// ===========================================================================

// LookupArgs are the LookupJob arguments. A waiter has Services; a worker
// has Service.
type LookupArgs struct {
	JobID    string   `json:"job_id"`
	WaiterID string   `json:"waiter_id,omitempty"`
	Services []string `json:"services,omitempty"`
	Service  string   `json:"service,omitempty"`
	IDs      []string `json:"ids"`
	Query    []string `json:"query"`
	Limit    []string `json:"limit"`
	Stream   string   `json:"stream_name"`
	UserID   int64    `json:"user_id"`
	User     string   `json:"user"`
	Start    string   `json:"start"`
	Deadline string   `json:"deadline"`
}

// Kind implements river.JobArgs.
func (LookupArgs) Kind() string { return "lookup_job" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (LookupArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: NormalQueue, MaxAttempts: LookupMaxAttempts}
}

// LookupWorker is LookupJob: a waiter fans the request out to one worker
// per service and sends the blended result; each worker sends its own
// result.
type LookupWorker struct {
	river.WorkerDefaults[LookupArgs]
	Deps *BulkDeps
}

// Timeout bounds a lookup job.
func (w *LookupWorker) Timeout(*river.Job[LookupArgs]) time.Duration { return time.Minute }

func (a LookupArgs) request() *lookup.Request { return lookup.NewRequest(a.IDs, a.Query, a.Limit) }

// StartLookup is LookupService.get_async: the waiter job for the services
// that handle the request.
func (d *BulkDeps) StartLookup(ctx context.Context, user cable.User, stream string, ids, query, limit []string) error {
	if d == nil || d.Client == nil {
		return ErrNoQueue
	}
	req := lookup.NewRequest(ids, query, limit)
	var keys []string
	for _, s := range d.Lookup.For(req) {
		keys = append(keys, s.Key)
	}
	start := time.Now().UTC()
	timeout := d.LookupTimeout
	if timeout <= 0 {
		timeout = lookup.DefaultTimeout
	}
	args := LookupArgs{
		JobID: NewJobID(), Services: keys, IDs: ids, Query: query, Limit: limit, Stream: stream,
		UserID: user.ID, User: user.Label, Start: start.Format(time.RFC3339Nano),
		Deadline: start.Add(timeout).Format(time.RFC3339Nano),
	}
	if _, err := d.Client.Insert(ctx, args, nil); err != nil {
		return fmt.Errorf("lookup job: %w", err)
	}
	return nil
}

// Work implements river.Worker.
func (w *LookupWorker) Work(ctx context.Context, job *river.Job[LookupArgs]) error {
	if job.Args.WaiterID != "" {
		return w.worker(ctx, job.Args)
	}
	return w.waiter(ctx, job.Args)
}

func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Now().UTC()
	}
	return t
}

func (w *LookupWorker) waiter(ctx context.Context, a LookupArgs) error {
	d := w.Deps
	r, err := d.Results.Create(ctx, uuidOf(a.JobID))
	if err != nil {
		return err
	}
	req := a.request()
	services := a.Services
	if services == nil {
		services = []string{}
	}
	d.sendMessage(ctx, a.Stream, a.UserID, rec.NewMap().
		Set("status", "STARTING").Set("service", services).Set("user", a.User).Set("job_id", a.JobID).
		Set("job_type", "waiter").Set("time", timeJSON(time.Now())).Set("duration", 0.0).
		Set("class", "LookupChannel::InitialResponse").Set("data", req.Hash()).Set("thread_id", "worker"), LookupResultPath)
	workers := map[string]string{}
	var order []string
	for _, s := range services {
		wa := a
		wa.Services, wa.Service, wa.WaiterID, wa.JobID = nil, s, a.JobID, NewJobID()
		if _, err := d.Client.Insert(ctx, wa, nil); err != nil {
			return fmt.Errorf("lookup worker: %w", err)
		}
		workers[wa.JobID] = s
		order = append(order, wa.JobID)
	}
	deadline := parseTime(a.Deadline)
	results := map[string]*rec.Map{}
	poll := d.Poll
	if poll <= 0 {
		poll = 100 * time.Millisecond
	}
	for len(results) < len(order) && time.Now().Before(deadline) {
		for _, id := range order {
			if results[id] != nil {
				continue
			}
			if out, err := d.Results.Column(ctx, uuidOf(id), "output"); err == nil && len(out) > 0 {
				var m map[string]any
				_ = json.Unmarshal(out, &m)
				results[id] = rec.NewMap().Set("raw", m)
			}
		}
		if len(results) < len(order) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(poll):
			}
		}
	}
	end := time.Now().UTC()
	status := "COMPLETE"
	if len(results) < len(order) {
		status = "TIMEOUT"
	}
	var responses []*lookup.Response
	var discard []string
	total := 0
	for _, id := range order {
		res := results[id]
		if res == nil {
			discard = append(discard, id)
			continue
		}
		raw, _ := res.Get("raw")
		m, _ := raw.(map[string]any)
		if st, _ := m["status"].(string); st == "LATE" {
			discard = append(discard, id)
		}
		resp := responseFrom(m)
		total += resp.Count()
		responses = append(responses, resp)
	}
	start := parseTime(a.Start)
	result := rec.NewMap().
		Set("status", status).Set("service", services).Set("user", a.User).Set("job_id", a.JobID).
		Set("job_type", "waiter").Set("time", timeJSON(end)).Set("duration", end.Sub(start).Seconds()).
		Set("count", total).Set("class", "LookupChannel::LookupResponse").
		Set("data", lookup.MergeData(responses, req)).Set("thread_id", "worker").
		Set("start_time", timeJSON(start)).Set("end_time", timeJSON(end))
	if len(discard) > 0 {
		result.Set("discard", discard)
	}
	if err := d.Results.Update(ctx, r, compact(result), nil, nil); err != nil {
		return err
	}
	d.sendMessage(ctx, a.Stream, a.UserID, result, LookupResultPath)
	return nil
}

// responseFrom rebuilds a worker response from its stored output.
func responseFrom(m map[string]any) *lookup.Response {
	r := &lookup.Response{}
	dm, _ := m["data"].(map[string]any)
	items, _ := dm["items"].(map[string]any)
	var list []lookup.Item
	keys := make([]string, 0, len(items))
	for k := range items {
		keys = append(keys, k)
	}
	sortStrings(keys)
	for _, k := range keys {
		l, _ := items[k].([]any)
		for _, e := range l {
			em, _ := e.(map[string]any)
			it := lookup.Item{}
			for f, v := range em {
				if vl, ok := v.([]any); ok {
					var s []string
					for _, x := range vl {
						s = append(s, fmt.Sprint(x))
					}
					it[f] = s
				} else {
					it[f] = v
				}
			}
			list = append(list, it)
		}
	}
	r.Data = lookup.NewData(list)
	return r
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func (w *LookupWorker) worker(ctx context.Context, a LookupArgs) error {
	d := w.Deps
	r, err := d.Results.Create(ctx, uuidOf(a.JobID))
	if err != nil {
		return err
	}
	svc := d.Lookup.Get(a.Service)
	var resp *lookup.Response
	if svc == nil {
		resp = &lookup.Response{Service: a.Service, Status: "failed", Err: fmt.Errorf("%w: %s", lookup.ErrUnknownService, a.Service)}
	} else {
		resp = svc.Lookup(ctx, a.request())
	}
	late := time.Now().After(parseTime(a.Deadline))
	status := "DONE"
	if late {
		status = "LATE"
	}
	h := resp.Hash()
	result := rec.NewMap().Set("status", status).Set("service", a.Service).Set("user", a.User).
		Set("job_id", a.JobID).Set("job_type", "worker").Set("time", timeJSON(time.Now())).
		Set("duration", resp.Duration)
	if late {
		result.Set("late", true)
	}
	cnt, _ := h.Get("count")
	dat, _ := h.Get("data")
	result.Set("count", cnt).Set("class", "LookupChannel::LookupResponse").Set("data", dat).Set("thread_id", "worker")
	var errv any
	if resp.Err != nil {
		errv = map[string]any{"error": resp.Err.Error()}
	}
	if err := d.Results.Update(ctx, r, compact(result), errv, resp.Diagnostic); err != nil {
		return err
	}
	d.sendMessage(ctx, a.Stream, a.UserID, result, LookupResultPath)
	return nil
}

// ===========================================================================
// SubmitJob
// ===========================================================================

// SubmitArgs are the SubmitJob (worker) arguments: one batch of a
// submission.
type SubmitArgs struct {
	JobID      string  `json:"job_id"`
	BatchID    string  `json:"batch_id"`
	ManifestID string  `json:"manifest_id"`
	Items      []int64 `json:"items"`
	Stream     string  `json:"stream_name"`
	UserID     int64   `json:"user_id"`
	User       string  `json:"user"`
	Start      string  `json:"start"`
}

// Kind implements river.JobArgs.
func (SubmitArgs) Kind() string { return "submit_job" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (SubmitArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: SubmitQueue, MaxAttempts: SubmitMaxAttempts}
}

// SubmitWorker is SubmitJob: one batch of items through the submission
// steps; the last batch to finish sends the COMPLETE message (in place of
// the GoodJob batch callback).
type SubmitWorker struct {
	river.WorkerDefaults[SubmitArgs]
	Deps *BulkDeps
}

// Timeout bounds a submission batch.
func (w *SubmitWorker) Timeout(*river.Job[SubmitArgs]) time.Duration { return 30 * time.Minute }

// StartSubmission is SubmitJob.perform_later(BatchSubmitRequest): the
// STARTING message, the batch record and one worker job per batch.
func (d *BulkDeps) StartSubmission(ctx context.Context, user cable.User, stream string, req submission.Request) error {
	if d == nil || d.Client == nil {
		return ErrNoQueue
	}
	batches := submission.Batches(req, d.Batch)
	batchID := NewJobID()
	start := time.Now().UTC()
	r, err := d.Results.Create(ctx, uuidOf(batchID))
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(batches))
	args := make([]SubmitArgs, 0, len(batches))
	for _, b := range batches {
		a := SubmitArgs{
			JobID: NewJobID(), BatchID: batchID, ManifestID: req.ManifestID, Items: b.Items, Stream: stream,
			UserID: user.ID, User: user.Label, Start: start.Format(time.RFC3339Nano),
		}
		ids = append(ids, a.JobID)
		args = append(args, a)
	}
	if err := d.Results.Update(ctx, r, map[string]any{"batch": ids, "done": []string{}, "user_id": user.ID}, nil, nil); err != nil {
		return err
	}
	var list []any
	for _, b := range batches {
		list = append(list, b.Hash())
	}
	if list == nil {
		list = []any{}
	}
	d.sendMessage(ctx, stream, user.ID, rec.NewMap().
		Set("status", "STARTING").Set("manifest_id", req.ManifestID).Set("user", user.Label).
		Set("job_id", batchID).Set("job_type", "waiter").Set("time", timeJSON(start)).Set("duration", 0.0).
		Set("class", "SubmitChannel::InitialResponse").Set("data", list).Set("thread_id", "worker").
		Set("start_time", timeJSON(start)), SubmitResultPath)
	for _, a := range args {
		if _, err := d.Client.Insert(ctx, a, nil); err != nil {
			return fmt.Errorf("submit job: %w", err)
		}
	}
	if len(args) == 0 {
		d.finishBatch(ctx, SubmitArgs{BatchID: batchID, ManifestID: req.ManifestID, Stream: stream, UserID: user.ID, User: user.Label, Start: start.Format(time.RFC3339Nano)})
	}
	return nil
}

// Work implements river.Worker.
func (w *SubmitWorker) Work(ctx context.Context, job *river.Job[SubmitArgs]) error {
	d := w.Deps
	a := job.Args
	r, err := d.Results.Create(ctx, uuidOf(a.JobID))
	if err != nil {
		return err
	}
	start := time.Now().UTC()
	step := func(name string, sr *submission.StepResult, s, e time.Time) {
		d.sendMessage(ctx, a.Stream, a.UserID, rec.NewMap().
			Set("status", "STEP").Set("step", name).Set("manifest_id", a.ManifestID).Set("user", a.User).
			Set("job_id", a.JobID).Set("job_type", "worker").Set("time", timeJSON(e)).
			Set("duration", float64(e.Sub(s).Microseconds()/100)/10000).
			Set("class", "SubmitChannel::StepResponse").Set("data", sr.Hash()).Set("thread_id", "worker").
			Set("start_time", timeJSON(s)).Set("end_time", timeJSON(e)), SubmitResultPath)
	}
	res, perr := d.Submission.Process(ctx, submission.Request{ManifestID: a.ManifestID, Items: a.Items}, step)
	end := time.Now().UTC()
	if perr != nil {
		_ = d.Results.Update(ctx, r, nil, map[string]any{"error": perr.Error()}, nil)
		if job.Attempt < job.MaxAttempts {
			return perr
		}
		res = submission.NewStepResult()
		res.Count = len(a.Items)
		for _, id := range a.Items {
			res.Failure[id] = perr.Error()
		}
	}
	result := rec.NewMap().Set("status", "DONE").Set("manifest_id", a.ManifestID).Set("user", a.User).
		Set("job_id", a.JobID).Set("job_type", "worker").Set("time", timeJSON(end)).
		Set("duration", end.Sub(start).Seconds()).Set("count", res.Count).
		Set("class", "SubmitChannel::FinalResponse").Set("data", res.Hash()).Set("thread_id", "worker").
		Set("start_time", timeJSON(start)).Set("end_time", timeJSON(end))
	if err := d.Results.Update(ctx, r, compact(result), nil, nil); err != nil {
		return err
	}
	d.sendMessage(ctx, a.Stream, a.UserID, result, SubmitResultPath)
	d.finishBatch(ctx, a)
	return nil
}

// finishBatch records a finished worker in the batch record and sends
// COMPLETE when it was the last one.
func (d *BulkDeps) finishBatch(ctx context.Context, a SubmitArgs) {
	last, err := d.Results.FinishBatchWorker(ctx, uuidOf(a.BatchID), a.JobID)
	if err != nil {
		if d.Logger != nil {
			d.Logger.Warn("submit batch", "batch", a.BatchID, "err", err)
		}
		return
	}
	if !last {
		return
	}
	start := parseTime(a.Start)
	end := time.Now().UTC()
	d.sendMessage(ctx, a.Stream, a.UserID, rec.NewMap().
		Set("status", "COMPLETE").Set("manifest_id", a.ManifestID).Set("user", a.User).
		Set("job_id", a.BatchID).Set("job_type", "waiter").Set("time", timeJSON(end)).
		Set("duration", end.Sub(start).Seconds()).Set("class", "SubmitChannel::FinalResponse").
		Set("thread_id", "worker").Set("start_time", timeJSON(start)).Set("end_time", timeJSON(end)), SubmitResultPath)
}

// JobOwner returns the user who started a job (from its River arguments or
// its batch record); ok false when unknown.
func JobOwner(ctx context.Context, db data.Models, jobID string) (int64, bool) {
	if db.DB == nil || !data.ValidUUID(jobID) {
		return 0, false
	}
	var uid *int64
	err := db.DB.QueryRow(ctx, `SELECT (args->>'user_id')::bigint FROM river_job
		WHERE kind IN ('lookup_job', 'submit_job') AND args->>'job_id' = $1 LIMIT 1`, jobID).Scan(&uid)
	if err == nil && uid != nil {
		return *uid, true
	}
	err = db.DB.QueryRow(ctx, `SELECT (output->>'user_id')::bigint FROM job_results
		WHERE active_job_id = $1 AND output ? 'batch' LIMIT 1`, jobID).Scan(&uid)
	if err == nil && uid != nil {
		return *uid, true
	}
	return 0, false
}

// ErrNoQueue is returned when no job queue is available (no database).
var ErrNoQueue = errors.New("no job queue")
