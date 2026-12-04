// Package handler serves the emma-index HTTP API: the Search API
// (GET /search) and the Ingest API (PUT /records, POST /recordDeletes,
// POST /recordGets), with the endpoints, payloads and status codes the
// Rails SearchService and IngestService clients expect (section 4d.1).
package handler

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/idsproject/emma/internal/gateway"
	"github.com/idsproject/emma/internal/index/schema"
	"github.com/idsproject/emma/internal/index/search"
	"github.com/idsproject/emma/util"
)

// HeaderAPIKey carries the Ingest API key (IngestService::Common#api_headers).
const HeaderAPIKey = "X-API-Key" //nolint:gosec,canonicalheader // header name (as the Rails client spells it), not a credential

// MaxRecords is the number of records accepted per Ingest API request ("The
// number of records to be updated at once is capped at 1000").
const MaxRecords = 1000

// maxBodyBytes bounds an Ingest API request body.
const maxBodyBytes = 64 << 20

// DocumentNotFound is the deletion message for an identifier that matches
// no record (the message the Rails client lists in
// Record::Submittable IGNORED_REMOVE_ERRORS); it is logged, not returned.
const DocumentNotFound = "Document not found"

// Handler holds the API dependencies.
type Handler struct {
	Backend search.Backend
	Enums   *schema.Enums
	Logger  *slog.Logger
	// APIKey is INGEST_API_KEY.
	APIKey string
}

func (h *Handler) logger(r *http.Request) *slog.Logger {
	return gateway.Logger(r.Context(), h.Logger)
}

// RequireAPIKey rejects, with 401, Ingest API requests whose X-API-Key
// header does not equal INGEST_API_KEY (compared in constant time). It does
// not depend on the gateway check, so it works in local mode too.
func (h *Handler) RequireAPIKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get(HeaderAPIKey)
		if h.APIKey == "" || subtle.ConstantTimeCompare([]byte(got), []byte(h.APIKey)) != 1 {
			h.logger(r).Warn("rejected ingest request without valid API key", "path", r.URL.Path)
			_ = util.Error(w, r, http.StatusUnauthorized, "invalid or missing "+HeaderAPIKey)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// fail logs err and writes the error envelope.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, callPath string, status int, msg string, err error) {
	util.EndpointError(util.ResponseData{Writer: w, Request: r, Logger: h.logger(r)},
		util.ResponseMessage{Error: err, Message: msg, CallPath: callPath, Status: status})
}

func writeJSON(w http.ResponseWriter, status int, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode response: %w", err)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, err = w.Write(b)
	return err
}

// ErrBody is the base error for an unusable Ingest API request body.
var ErrBody = errors.New("invalid request body")

// readList reads a request body holding a JSON array of 1 to [MaxRecords]
// documents.
func readList(w http.ResponseWriter, r *http.Request) ([]json.RawMessage, error) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBody, err)
	}
	var list []json.RawMessage
	if err := json.Unmarshal(bytes.TrimSpace(body), &list); err != nil {
		return nil, fmt.Errorf("%w: expected a JSON array of records", ErrBody)
	}
	switch {
	case len(list) == 0:
		return nil, fmt.Errorf("%w: no records", ErrBody)
	case len(list) > MaxRecords:
		return nil, fmt.Errorf("%w: %d records exceeds the limit of %d", ErrBody, len(list), MaxRecords)
	}
	return list, nil
}

// errorEntry is one key of an Ingest API error object.
type errorEntry struct {
	key  string
	msgs []string
}

// writeErrors writes {"key": [messages], ...} with keys in request order.
func writeErrors(w http.ResponseWriter, status int, entries []errorEntry) error {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, e := range entries {
		if i > 0 {
			buf.WriteByte(',')
		}
		k, err := json.Marshal(e.key)
		if err != nil {
			return err
		}
		v, err := json.Marshal(e.msgs)
		if err != nil {
			return err
		}
		buf.Write(k)
		buf.WriteByte(':')
		buf.Write(v)
	}
	buf.WriteByte('}')
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, err := w.Write(buf.Bytes())
	return err
}

// accepted writes 202 with an empty body: IngestService#transmit treats a
// 202 response with a body as an error.
func accepted(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusAccepted)
}
