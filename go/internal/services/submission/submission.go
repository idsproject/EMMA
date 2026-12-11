// Package submission translates SubmissionService (app/services/
// submission_service/**): the bulk submission of manifest items as EMMA
// entries in batches, each item going through the server-side steps cache
// (wait for the uploaded file), promote (move it to permanent storage),
// index (emma-index Ingest API) and entry (the Upload record).
//
// The steps are retry-safe (a SubmitJob worker may run again): an item keeps
// its submission id once assigned, an already promoted file is not copied
// again, indexing replaces the record (PUT), the entry step reuses the Upload
// of the submission id, and an item that fails after indexing is removed
// from the index again (not-found ignored).
package submission

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/fileformat"
	recingest "github.com/idsproject/emma/internal/records/ingest"
	"github.com/idsproject/emma/internal/records/manifest"
	rec "github.com/idsproject/emma/internal/records/search"
	recupload "github.com/idsproject/emma/internal/records/upload"
	"github.com/idsproject/emma/internal/services/ingest"
	"github.com/idsproject/emma/internal/storage"
)

// Defaults of en.emma.service.submission._template.
const (
	DefaultBatch = 6
	MinBatch     = 2
	MaxBatch     = 999
	DefaultSlice = 3
	// DefaultTimeout is the per-item step timeout (5 seconds).
	DefaultTimeout = 5 * time.Second
)

// ServerSteps are SubmissionService::SERVER_STEPS in order.
var ServerSteps = []string{"cache", "promote", "index", "entry"}

// Request is SubmissionService::SubmitRequest: the items of one manifest.
type Request struct {
	ManifestID string  `json:"manifest_id"`
	Items      []int64 `json:"items"`
}

// Hash is Request#to_h (sent in the STARTING message).
func (r Request) Hash() *rec.Map {
	items := make([]string, 0, len(r.Items))
	for _, id := range r.Items {
		items = append(items, strconv.FormatInt(id, 10))
	}
	return rec.NewMap().Set("manifest_id", r.ManifestID).Set("items", items)
}

// Batches is BatchSubmitRequest: the items split into requests of the
// batch size (batch_size_for: none below MinBatch items).
func Batches(r Request, batch int) []Request {
	if batch <= 0 {
		batch = DefaultBatch
	}
	batch = min(batch, MaxBatch, len(r.Items))
	if batch < MinBatch {
		batch = 1
	}
	var out []Request
	for i := 0; i < len(r.Items); i += batch {
		out = append(out, Request{ManifestID: r.ManifestID, Items: append([]int64{}, r.Items[i:min(i+batch, len(r.Items))]...)})
	}
	return out
}

// StepResult is SubmissionService::StepResult.
type StepResult struct {
	Count     int
	Invalid   []string
	Submitted []int64
	// Success values are a message or a hash; Failure values are messages.
	Success map[int64]any
	Failure map[int64]string
}

// NewStepResult returns an empty result.
func NewStepResult() *StepResult {
	return &StepResult{Invalid: []string{}, Submitted: []int64{}, Success: map[int64]any{}, Failure: map[int64]string{}}
}

func sortedIDs[T any](m map[int64]T) []int64 {
	ids := make([]int64, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// Hash is StepResult#finalize as sent on the channel: count, invalid,
// submitted, success, failure (failure values {error: message}).
func (s *StepResult) Hash() *rec.Map {
	sub := append([]int64{}, s.Submitted...)
	slices.Sort(sub)
	succ := rec.NewMap()
	for _, id := range sortedIDs(s.Success) {
		succ.Set(strconv.FormatInt(id, 10), s.Success[id])
	}
	fail := rec.NewMap()
	for _, id := range sortedIDs(s.Failure) {
		fail.Set(strconv.FormatInt(id, 10), rec.NewMap().Set("error", s.Failure[id]))
	}
	inv := append([]string{}, s.Invalid...)
	sort.Strings(inv)
	return rec.NewMap().Set("count", s.Count).Set("invalid", inv).Set("submitted", sub).
		Set("success", succ).Set("failure", fail)
}

// StepFunc receives the result of each step (the STEP messages).
type StepFunc func(step string, result *StepResult, start, end time.Time)

// Service is the submission service.
type Service struct {
	Items     *data.ManifestItemModel
	Manifests data.ManifestModel
	Uploads   data.UploadModel
	Storage   *storage.Storage
	Ingest    *ingest.Client
	// Cfg is the Upload field configuration (parse_emma_data).
	Cfg    *recupload.Config
	Naming *fileformat.Naming
	SIDs   *recupload.SIDGenerator
	// MissingTitle is config_term(:ingest, :missing_title).
	MissingTitle string
	// Slice is the number of items per step (DEF_SLICE).
	Slice int
	// Timeout is the per-item step timeout; Poll the cache step interval.
	Timeout time.Duration
	Poll    time.Duration
	Logger  *slog.Logger
	// Now returns the current time (tests).
	Now func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// errSimulation is "submit_batch: simulation is disallowed".
var errSimulation = errors.New("submit_batch: simulation is disallowed")

// ErrSimulation is returned for simulated submissions (SIMULATION_ALLOWED
// is false).
var ErrSimulation = errSimulation

// Process is batch_create / submit_batch for one request: the items are
// validated, given submission ids and taken through the server steps in
// slices; step receives the result after each step.
func (s *Service) Process(ctx context.Context, req Request, step StepFunc) (*StepResult, error) {
	result := NewStepResult()
	result.Count = len(req.Items)
	mf, err := s.Manifests.Get(ctx, req.ManifestID)
	if err != nil {
		return nil, fmt.Errorf("submit: manifest %s: %w", req.ManifestID, err)
	}
	var ids []int64
	for _, id := range req.Items {
		if id <= 0 {
			result.Invalid = append(result.Invalid, strconv.FormatInt(id, 10))
			continue
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	items, err := s.Items.List(ctx, data.ItemQuery{Manifest: mf.ID, IDs: ids})
	if err != nil {
		return nil, err
	}
	found := map[int64]bool{}
	var recs []*data.ManifestItem
	for i := range items {
		it := &items[i]
		found[it.ID] = true
		if it.SubmissionID == nil || *it.SubmissionID == "" {
			sid := s.SIDs.Next(s.now())
			it.SubmissionID = &sid
			if err := s.Items.Write(ctx, it); err != nil {
				return nil, err
			}
		}
		recs = append(recs, it)
		result.Submitted = append(result.Submitted, it.ID)
	}
	for _, id := range ids {
		if !found[id] {
			result.Invalid = append(result.Invalid, strconv.FormatInt(id, 10))
		}
	}
	slice := s.Slice
	if slice <= 0 {
		slice = DefaultSlice
	}
	for i := 0; i < len(recs); i += slice {
		part := recs[i:min(i+slice, len(recs))]
		for _, st := range ServerSteps {
			var live []*data.ManifestItem
			for _, r := range part {
				if _, failed := result.Failure[r.ID]; !failed {
					live = append(live, r)
				}
			}
			if len(live) == 0 {
				break
			}
			sr := NewStepResult()
			sr.Count = len(live)
			for _, r := range live {
				sr.Submitted = append(sr.Submitted, r.ID)
			}
			start := s.now()
			s.runStep(ctx, mf, st, live, sr)
			if step != nil {
				step(st, sr, start, s.now())
			}
			for id, v := range sr.Success {
				result.Success[id] = v
			}
			for id, msg := range sr.Failure {
				result.Failure[id] = msg
				if st == "entry" {
					s.unindex(ctx, find(live, id))
				}
			}
		}
	}
	for id := range result.Failure {
		delete(result.Success, id)
	}
	return result, nil
}

func find(list []*data.ManifestItem, id int64) *data.ManifestItem {
	for _, it := range list {
		if it.ID == id {
			return it
		}
	}
	return nil
}

func (s *Service) runStep(ctx context.Context, mf *data.Manifest, st string, recs []*data.ManifestItem, sr *StepResult) {
	switch st {
	case "cache":
		s.awaitUpload(ctx, recs, sr)
	case "promote":
		for _, r := range recs {
			if err := s.promote(ctx, r); err != nil {
				sr.Failure[r.ID] = err.Error()
			} else {
				sr.Success[r.ID] = "stored"
			}
		}
	case "index":
		s.index(ctx, recs, sr)
	case "entry":
		for _, r := range recs {
			up, err := s.entry(ctx, mf, r)
			if err != nil {
				sr.Failure[r.ID] = err.Error()
				continue
			}
			sr.Success[r.ID] = rec.NewMap().Set("upload_id", up.ID).Set("submission_id", strOf(up.SubmissionID))
		}
	}
}

func strOf(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// awaitUpload is await_upload: poll until each item's file has been
// uploaded (file_data with storage), or the deadline (timeout per item
// plus a second per MB) passes.
func (s *Service) awaitUpload(ctx context.Context, recs []*data.ManifestItem, sr *StepResult) {
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	poll := s.Poll
	if poll <= 0 {
		poll = time.Second
	}
	var mb int64
	for _, r := range recs {
		if fd := data.ItemFileData(r); fd != nil {
			if md, ok := fd["metadata"].(map[string]any); ok {
				if sz, ok := md["size"].(float64); ok {
					mb += int64(sz) / (1 << 20)
				}
			}
		}
	}
	deadline := s.now().Add(timeout*time.Duration(len(recs)) + time.Duration(mb)*time.Second)
	pending := append([]*data.ManifestItem{}, recs...)
	for {
		var still []*data.ManifestItem
		for _, r := range pending {
			cur, err := s.Items.Get(ctx, r.ID)
			if err == nil {
				*r = *cur
			}
			if manifest.FileUploadData(data.ItemFileData(r)) != nil {
				sr.Success[r.ID] = "uploaded"
			} else {
				still = append(still, r)
			}
		}
		pending = still
		if len(pending) == 0 || !s.now().Before(deadline) || ctx.Err() != nil {
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(poll):
		}
	}
	for _, r := range pending {
		sr.Failure[r.ID] = "timed out"
	}
}

func fileData(r *data.ManifestItem) (storage.FileData, bool) {
	fd := manifest.FileUploadData(data.ItemFileData(r))
	if fd == nil {
		return storage.FileData{}, false
	}
	b, _ := json.Marshal(fd)
	var f storage.FileData
	if json.Unmarshal(b, &f) != nil || f.ID == "" {
		return storage.FileData{}, false
	}
	return f, true
}

// promote is promote_file: the cached file moved to permanent storage
// (skipped when it is stored already).
func (s *Service) promote(ctx context.Context, r *data.ManifestItem) error {
	f, ok := fileData(r)
	if !ok {
		return errPromote
	}
	if f.Storage == storage.Store {
		return nil
	}
	if s.Storage == nil {
		return errPromote
	}
	out, err := s.Storage.Promote(ctx, f)
	if err != nil {
		s.log().Warn("submission: promote failed", "item", r.ID, "err", err)
		return errPromote
	}
	r.FileData = []byte(out.JSON())
	return s.Items.Write(ctx, r)
}

var errPromote = errors.New("promote_file failed")

func (s *Service) log() *slog.Logger {
	if s.Logger != nil {
		return s.Logger
	}
	return slog.Default()
}

// EmmaMetadata is ManifestItem#emma_metadata: the EMMA data columns parsed
// as emma_data, with emma_repository, emma_repositoryRecordId and
// emma_retrievalLink filled.
func (s *Service) EmmaMetadata(r *data.ManifestItem) *recupload.Meta {
	m := recupload.NewMeta()
	for _, col := range data.ItemColumns() {
		if slices.Contains(data.ItemRecordKeys, col) || col == "repository" || col == "file_data" {
			continue
		}
		if s.Cfg != nil && s.Cfg.EmmaField(col) == nil {
			continue
		}
		v := data.ItemValue(r, col)
		if v == nil {
			continue
		}
		if t, ok := v.(string); ok && strings.Contains(t, data.LineJoin) {
			v = strings.Split(t, data.LineJoin)
		}
		m.Set(col, v)
	}
	if s.Cfg != nil {
		m = s.Cfg.ParseEmmaData(m, false)
	}
	repo := strOf(r.Repository)
	if repo == "" {
		repo = data.DefaultRepository
	}
	if m.Str("emma_repository") == "" {
		m.Set("emma_repository", repo)
	}
	if m.Str("emma_repositoryRecordId") == "" {
		m.Set("emma_repositoryRecordId", strOf(r.SubmissionID))
	}
	if m.Str("emma_retrievalLink") == "" {
		m.Set("emma_retrievalLink", s.Uploads.RetrievalLink(m.Str("emma_repositoryRecordId"), ""))
	}
	return m
}

func (s *Service) source(r *data.ManifestItem) recingest.Source {
	return recingest.Source{
		Meta: s.EmmaMetadata(r), Repository: data.DefaultRepository, SubmissionID: strOf(r.SubmissionID),
		Fmt: strOf(r.DcFormat), UpdatedAt: s.now().Format("2006-01-02"),
	}
}

func (s *Service) ingestOptions() recingest.Options {
	o := recingest.Options{MissingTitle: s.MissingTitle, RetrievalLink: func(rid string) string { return s.Uploads.RetrievalLink(rid, "") }}
	if s.Naming != nil {
		o.MetadataFmt = s.Naming.MetadataFmt
	}
	return o
}

// index is add_to_index: PUT /records; items named by the ingest errors
// fail, a general error fails them all; indexed items get last_indexed.
func (s *Service) index(ctx context.Context, recs []*data.ManifestItem, sr *StepResult) {
	if s.Ingest == nil {
		for _, r := range recs {
			sr.Failure[r.ID] = "add_to_index failed"
		}
		return
	}
	records := make([]*recingest.Record, 0, len(recs))
	for _, r := range recs {
		records = append(records, recingest.New(s.source(r), s.ingestOptions()))
	}
	err := s.Ingest.PutRecords(ctx, records)
	if err != nil {
		var ie *ingest.Error
		if errors.As(err, &ie) && len(ie.ByIndex) > 0 {
			for n, msg := range ie.ByIndex {
				if n >= 1 && n <= len(recs) {
					sr.Failure[recs[n-1].ID] = msg
				}
			}
		} else {
			for _, r := range recs {
				sr.Failure[r.ID] = err.Error()
			}
		}
	}
	now := s.now()
	for _, r := range recs {
		if _, failed := sr.Failure[r.ID]; failed {
			continue
		}
		r.LastIndexed = &now
		if werr := s.Items.Write(ctx, r); werr != nil {
			sr.Failure[r.ID] = werr.Error()
			continue
		}
		sr.Success[r.ID] = "indexed"
	}
}

// unindex removes a failed item from the index (not-found ignored).
func (s *Service) unindex(ctx context.Context, r *data.ManifestItem) {
	if r == nil || s.Ingest == nil || r.LastIndexed == nil {
		return
	}
	ids := recingest.IdentifiersFor(s.source(r), nil)
	if len(ids) == 0 {
		return
	}
	if err := s.Ingest.DeleteRecords(ctx, ids); err != nil {
		s.log().Warn("submission: index rollback failed", "item", r.ID, "err", err)
	}
}

// entry is create_entry: the Upload of the submission (state completed,
// phase create), reused when it exists already; the item gets last_submit.
func (s *Service) entry(ctx context.Context, mf *data.Manifest, r *data.ManifestItem) (*data.Upload, error) {
	sid := strOf(r.SubmissionID)
	up, err := s.Uploads.LatestForSID(ctx, sid)
	if err != nil && !errors.Is(err, data.ErrRecordNotFound) {
		return nil, err
	}
	if up == nil {
		f, _ := fileData(r)
		meta := s.EmmaMetadata(r)
		fmtv := strOf(r.DcFormat)
		if fmtv == "" && s.Naming != nil {
			fmtv = s.Naming.MetadataFmt(f.Extension())
		}
		repo, state, phase := data.DefaultRepository, "completed", "create"
		emma := meta.JSON()
		fd := f.JSON()
		ext := f.Extension()
		u := &data.Upload{
			UserID: mf.UserID, Repository: &repo, SubmissionID: &sid, Fmt: nonEmpty(fmtv), Ext: nonEmpty(ext),
			State: &state, Phase: &phase, EmmaData: &emma, FileData: &fd,
		}
		if up, err = s.Uploads.Insert(ctx, u); err != nil {
			return nil, fmt.Errorf("create_entry: %w", err)
		}
	}
	now := s.now()
	r.LastSubmit = &now
	if err := s.Items.Write(ctx, r); err != nil {
		return nil, err
	}
	return up, nil
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
