// Package ingest is the EMMA Unified Ingest API client
// (app/services/ingest_service/**): IngestService::Action::Submissions
// #put_records, #delete_records and #get_records against emma-index, with
// the response handling of IngestService::Common#transmit (a 207 response,
// or a 202 with a body, is an error) and the error message formats of
// IngestService::Error (parse_create_errors, parse_delete_errors).
package ingest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/idsproject/emma/internal/i18n"
	rec "github.com/idsproject/emma/internal/records/ingest"
	"github.com/idsproject/emma/internal/services/transport"
)

// Client calls the Ingest API of emma-index (EMMA_INDEX_URL).
type Client struct {
	BaseURL string
	HTTP    *http.Client
	Store   *i18n.Store
	// MaxSize is INGEST_MAX_SIZE (records per request).
	MaxSize int
	// Disabled is DISABLE_UPLOAD_INDEX_UPDATE: requests are skipped and
	// reported as successful.
	Disabled bool
}

// New returns a client for baseURL. Requests carry X-API-Key
// (INGEST_API_KEY) and X-Gateway-Auth (GATEWAY_SHARED_SECRET).
func New(baseURL, apiKey, gatewaySecret string, store *i18n.Store, maxSize int) *Client {
	h := http.Header{}
	if apiKey != "" {
		h.Set("X-API-Key", apiKey)
	}
	if gatewaySecret != "" {
		h.Set("X-Gateway-Auth", gatewaySecret)
	}
	h.Set("Content-Type", "application/json")
	if maxSize <= 0 {
		maxSize = 1000
	}
	return &Client{
		BaseURL: strings.TrimSuffix(baseURL, "/"),
		HTTP:    transport.New(transport.DefaultTimeout, h),
		Store:   store,
		MaxSize: maxSize,
	}
}

// Error is a failed Ingest API request.
type Error struct {
	// Status is the HTTP status (0 when the service could not be reached).
	Status int
	// ByIndex holds per-document messages by 1-based document number.
	ByIndex map[int]string
	// Messages are the parsed messages (each "N - problem" for document
	// errors).
	Messages []string
	Err      error
}

func (e *Error) Error() string {
	name := "EMMA Unified Ingest service"
	if len(e.Messages) > 0 {
		return name + " error: " + strings.Join(e.Messages, "; ")
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return name + " error: HTTP " + strconv.Itoa(e.Status)
}

func (e *Error) Unwrap() error { return e.Err }

// ErrTooMany is returned when a request exceeds INGEST_MAX_SIZE.
var ErrTooMany = errors.New("too many records for the Ingest API")

// ErrNoInput is IngestService::NoInputError (an empty request).
var ErrNoInput = errors.New("Empty request sent to EMMA Unified Ingest service")

// PutRecords is IngestService#put_records (PUT /records).
func (c *Client) PutRecords(ctx context.Context, records []*rec.Record) error {
	if len(records) == 0 {
		return ErrNoInput
	}
	return c.send(ctx, http.MethodPut, "/records", records, len(records), false)
}

// DeleteRecords is IngestService#delete_records (POST /recordDeletes).
// "Document not found" problems are ignored (IGNORED_REMOVE_ERRORS).
func (c *Client) DeleteRecords(ctx context.Context, ids []rec.Identifier) error {
	if len(ids) == 0 {
		return ErrNoInput
	}
	return c.send(ctx, http.MethodPost, "/recordDeletes", ids, len(ids), true)
}

// GetRecords is IngestService#get_records (POST /recordGets): the raw
// JSON records found.
func (c *Client) GetRecords(ctx context.Context, ids []rec.Identifier) ([]json.RawMessage, error) {
	if len(ids) == 0 {
		return nil, ErrNoInput
	}
	body, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	resp, data, err := c.do(ctx, http.MethodPost, "/recordGets", body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, c.responseError(resp.StatusCode, data, false)
	}
	var out []json.RawMessage
	if err := json.Unmarshal(data, &out); err != nil {
		var wrapped struct {
			Records []json.RawMessage `json:"records"`
		}
		if err2 := json.Unmarshal(data, &wrapped); err2 != nil {
			return nil, &Error{Status: resp.StatusCode, Err: fmt.Errorf("parse recordGets: %w", err)}
		}
		out = wrapped.Records
	}
	return out, nil
}

func (c *Client) send(ctx context.Context, method, path string, payload any, n int, deleting bool) error {
	if c.Disabled {
		return nil
	}
	if n > c.MaxSize {
		return fmt.Errorf("%w: %d > %d", ErrTooMany, n, c.MaxSize)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	resp, data, err := c.do(ctx, method, path, body)
	if err != nil {
		return err
	}
	switch {
	case resp.StatusCode == http.StatusAccepted && len(bytes.TrimSpace(data)) == 0:
		return nil
	case resp.StatusCode == http.StatusOK && len(bytes.TrimSpace(data)) == 0:
		return nil
	}
	e := c.responseError(resp.StatusCode, data, deleting)
	if deleting && len(e.Messages) == 0 && len(e.ByIndex) == 0 && e.Status < 300 {
		return nil
	}
	return e
}

func (c *Client) do(ctx context.Context, method, path string, body []byte) (*http.Response, []byte, error) {
	if c.BaseURL == "" {
		return nil, nil, &Error{Err: errors.New("EMMA_INDEX_URL is not configured")}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return nil, nil, &Error{Err: fmt.Errorf("EMMA Unified Ingest service timeout: %w", err)}
		}
		return nil, nil, &Error{Err: fmt.Errorf("EMMA Unified Ingest service connection failed: %w", err)}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return resp, nil, &Error{Status: resp.StatusCode, Err: err}
	}
	return resp, data, nil
}

var (
	reDocument = regexp.MustCompile(`^document-\d+`)
	reRecordID = regexp.MustCompile(`^[^-]+-[^-]+-[^-]+`)
	reRequired = regexp.MustCompile(`(?i)required\s+property`)
	rePropName = regexp.MustCompile(`^\W*([\w_]+)\W*.*$`)
	reFieldErr = regexp.MustCompile(`^\s*([^\s,]+),\d+\s*:\s*(.+?)\s*$`)
	reDocNum   = regexp.MustCompile(`^.*?(\d+)\s*$`)
)

// IgnoredRemoveErrors are UploadWorkflow::External::IGNORED_REMOVE_ERRORS.
var IgnoredRemoveErrors = []string{"Document not found"}

func (c *Client) term(key string) string {
	if c.Store == nil {
		return key
	}
	return c.Store.ConfigTerm(nil, "ingest", key)
}

// responseError is IngestService::Error#extract_json.
func (c *Client) responseError(status int, data []byte, deleting bool) *Error {
	e := &Error{Status: status, ByIndex: map[int]string{}}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil || len(obj) == 0 {
		if msg := envelopeMessage(data); msg != "" {
			e.Messages = []string{msg}
		}
		return e
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.SliceStable(keys, func(i, j int) bool {
		return docNum(keys[i]) < docNum(keys[j]) || (docNum(keys[i]) == docNum(keys[j]) && keys[i] < keys[j])
	})
	first := strings.ToLower(keys[0])
	switch {
	case reDocument.MatchString(first):
		for _, k := range keys {
			n := docNum(k)
			msg := c.createProblem(stringList(obj[k]))
			if deleting && ignored(msg) {
				continue
			}
			e.ByIndex[n] = msg
			e.Messages = append(e.Messages, strconv.Itoa(n)+" - "+msg)
		}
	case reRecordID.MatchString(first):
		for _, k := range keys {
			problems := strings.Join(stringList(obj[k]), "; ")
			if deleting && ignored(problems) {
				continue
			}
			parts := strings.Split(k, "-")
			e.Messages = append(e.Messages, parts[1]+" - "+problems)
		}
	default:
		if msg := envelopeMessage(data); msg != "" {
			e.Messages = []string{msg}
		}
	}
	return e
}

func ignored(msg string) bool {
	for _, s := range IgnoredRemoveErrors {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

func docNum(k string) int {
	m := reDocNum.FindStringSubmatch(k)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

func stringList(raw json.RawMessage) []string {
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		return list
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return []string{s}
	}
	return []string{string(raw)}
}

func envelopeMessage(data []byte) string {
	var env struct {
		Message any `json:"message"`
	}
	if err := json.Unmarshal(data, &env); err == nil && env.Message != nil {
		return fmt.Sprint(env.Message)
	}
	return ""
}

// createProblem is parse_create_errors for one document.
func (c *Client) createProblem(val []string) string {
	var issues []string
	var props, rest []string
	for _, v := range val {
		if reRequired.MatchString(v) {
			props = append(props, rePropName.ReplaceAllString(v, "$1"))
		} else {
			rest = append(rest, v)
		}
	}
	if len(props) > 0 {
		tag := c.term("missing_field")
		if len(props) > 1 {
			tag += "s"
		}
		issues = append(issues, tag+": "+strings.Join(props, ", "))
	}
	if len(rest) > 0 {
		var order []string
		fields := map[string][]string{}
		var other []string
		for _, v := range rest {
			if m := reFieldErr.FindStringSubmatch(v); m != nil {
				if _, ok := fields[m[1]]; !ok {
					order = append(order, m[1])
				}
				fields[m[1]] = append(fields[m[1]], m[2])
				continue
			}
			other = append(other, v)
		}
		for _, f := range order {
			errs := fields[f]
			list := "'" + errs[0] + "'"
			if len(errs) > 1 {
				var parts []string
				for i, e := range errs {
					parts = append(parts, strconv.Itoa(i)+" - '"+e+"'")
				}
				list = "[" + strings.Join(parts, ", ") + "]"
			}
			issues = append(issues, "field '"+f+"': "+list)
		}
		issues = append(issues, other...)
	}
	if len(issues) == 0 {
		issues = append(issues, c.term("unknown"))
	}
	return strings.Join(issues, "; ")
}
