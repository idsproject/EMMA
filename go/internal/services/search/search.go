// Package search is the EMMA Unified Search API client (app/services/
// search_service/**): SearchService::Action::Records#get_records and
// #get_record against emma-index, with the parameter rules of
// SearchService::Common#get_parameters.
package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/records/pubid"
	rec "github.com/idsproject/emma/internal/records/search"
	"github.com/idsproject/emma/internal/services/transport"
	"github.com/idsproject/emma/internal/web"
)

// Client calls the Search API of emma-index (EMMA_INDEX_URL). It is the only
// search engine: the "engine" URL parameter can never select another host.
type Client struct {
	BaseURL string
	HTTP    *http.Client
	Repos   *rec.Repositories
	// Formats are the DublinCoreFormat values (publisher-only searches).
	Formats []string
}

// New returns a client for baseURL. Requests carry X-API-Key (INGEST_API_KEY)
// and X-Gateway-Auth (GATEWAY_SHARED_SECRET) so emma-index accepts the
// server-to-server call.
func New(baseURL, apiKey, gatewaySecret string, repos *rec.Repositories, formats []string) *Client {
	h := http.Header{}
	if apiKey != "" {
		h.Set("X-API-Key", apiKey)
	}
	if gatewaySecret != "" {
		h.Set("X-Gateway-Auth", gatewaySecret)
	}
	h.Set("Accept", "application/json")
	return &Client{
		BaseURL: strings.TrimSuffix(baseURL, "/"),
		HTTP:    transport.New(transport.DefaultTimeout, h),
		Repos:   repos,
		Formats: formats,
	}
}

// ErrorKind names the ApiService::Error subclass (the key under
// "en.emma.error.search" / "en.emma.error.api").
type ErrorKind string

// Error kinds.
const (
	ErrConnect  ErrorKind = "connect"
	ErrTimeout  ErrorKind = "timeout"
	ErrResponse ErrorKind = "response"
	ErrParse    ErrorKind = "parse"
	ErrRequest  ErrorKind = "request"
	ErrRedirect ErrorKind = "redirection"
)

// Error is a failed Search API call.
type Error struct {
	Kind ErrorKind
	// Status is the HTTP status of the response (0 without a response).
	Status int
	// Detail is the message reported by the service, if any.
	Detail string
	Err    error
}

func (e *Error) Error() string {
	if e.Detail != "" {
		return e.Detail
	}
	if e.Err != nil {
		return string(e.Kind) + ": " + e.Err.Error()
	}
	return string(e.Kind)
}

func (e *Error) Unwrap() error { return e.Err }

// Message is the ExecReport topic: "<service name> error: <detail>", or the
// configured message for the error kind.
func (e *Error) Message(store *i18n.Store) string {
	name := lookup(store, "emma.error.search._name")
	if e.Detail != "" {
		return name + " error: " + e.Detail
	}
	tmpl := lookup(store, "emma.error.search."+string(e.Kind))
	if tmpl == "" {
		tmpl = lookup(store, "emma.error.api."+string(e.Kind))
	}
	if tmpl == "" {
		tmpl = lookup(store, "emma.error.api._default")
	}
	svc := name
	if svc != "" {
		svc = strings.ToUpper(svc[:1]) + svc[1:]
	}
	return i18n.Interpolate(tmpl, map[string]any{"service": name, "Service": svc})
}

func lookup(store *i18n.Store, key string) string {
	v, _ := store.Lookup(key)
	s, _ := v.(string)
	return s
}

// Result is Search::Message::SearchRecordList: the records of one Search
// API response (empty on error).
type Result struct {
	Records []*rec.Record
	Err     *Error
}

// Aliases are the get_records parameter aliases.
var aliases = map[string]string{
	"author":     "creator",
	"fmt":        "format",
	"keyword":    "q",
	"limit":      "size",
	"offset":     "from",
	"prev_id":    "searchAfterId",
	"prev_value": "searchAfterValue",
	"query":      "q",
}

// optional are the get_records optional parameters.
var optional = []string{
	"q", "creator", "title", "identifier", "publisher", "format", "formatFeature",
	"formatVersion", "accessibilityFeature", "repository", "collection",
	"lastRemediationDate", "publicationDate", "sortDate", "sort",
	"searchAfterId", "searchAfterValue", "size", "from", "group",
}

// multi are the parameters sent as repeated values.
var multi = []string{"format", "formatFeature", "accessibilityFeature", "collection", "group"}

// serviceOpt are ApiService::SERVICE_OPT (never sent).
var serviceOpt = []string{"fatal", "no_exception", "no_redirect"}

// nonPublisherSearch are SearchService::Common::NON_PUBLISHER_SEARCH.
var nonPublisherSearch = []string{
	"accessibilityFeature", "collection", "formatFeature", "formatVersion", "from",
	"group", "lastRemediationDate", "publicationDate", "repository",
	"searchAfterId", "searchAfterValue", "size", "sort", "sortDate",
	"fatal", "no_exception", "no_redirect", "publisher",
}

// DefaultSort is SearchSort's default value.
const DefaultSort = "relevance"

var reOCLCZeros = regexp.MustCompile(`:0+`)

// quote is Emma::Common::FormatMethods#quote for one term.
func quote(term string) string {
	term = strings.TrimSpace(term)
	for _, q := range []string{`"`, "'", "\u201C", "\u201D", "\u2018", "\u2019"} {
		if len(term) >= 2*len(q) && strings.HasPrefix(term, q) && strings.HasSuffix(term, q) {
			return term
		}
	}
	return `"` + term + `"`
}

// Query is SearchService::Common#get_parameters for get_records: the
// emma-index query for the request options.
func (c *Client) Query(opt *web.Params) url.Values {
	opt = opt.Clone()
	for _, k := range []string{"prev_id", "prev_value"} {
		if v := opt.Get(k); v != "" {
			if u, err := url.QueryUnescape(v); err == nil {
				opt.Set(k, u)
			}
		}
	}
	// ApiService::Common#get_parameters.
	type entry struct {
		vals  []string
		multi bool
	}
	result := map[string]entry{}
	var order []string
	// Canonical names first, then aliases (an alias value replaces the
	// canonical one, as in Rails: "query=sea" with the null search "q=*"
	// sends q=sea).
	keys := opt.Keys()
	slices.SortStableFunc(keys, func(a, b string) int {
		ai, bi := aliases[a] != "", aliases[b] != ""
		switch {
		case ai == bi:
			return 0
		case bi:
			return -1
		}
		return 1
	})
	for _, k := range keys {
		if !slices.Contains(optional, k) && aliases[k] == "" && !slices.Contains(serviceOpt, k) {
			continue
		}
		if slices.Contains(serviceOpt, k) {
			continue
		}
		vals := opt.Values(k)
		isArray := opt.IsArray(k) && len(vals) > 1
		if !isArray && len(vals) > 0 {
			vals = vals[len(vals)-1:]
		}
		if len(vals) == 0 || (len(vals) == 1 && strings.TrimSpace(vals[0]) == "") {
			continue
		}
		name := k
		if a := aliases[k]; a != "" {
			name = a
		}
		isMulti := slices.Contains(multi, name)
		if isArray && !isMulti {
			q := make([]string, len(vals))
			for i, v := range vals {
				q[i] = quote(v)
			}
			vals = []string{strings.Join(q, " ")}
		}
		if _, seen := result[name]; !seen {
			order = append(order, name)
		}
		result[name] = entry{vals: vals, multi: isMulti}
	}
	get := func(k string) string {
		if e, ok := result[k]; ok && len(e.vals) > 0 {
			return e.vals[0]
		}
		return ""
	}
	// Identifiers within keyword searches.
	if strings.TrimSpace(get("q")) != "" || strings.TrimSpace(get("identifier")) != "" {
		var ids, words []string
		for _, t := range strings.Fields(get("q")) {
			if id := pubid.Cast(t, true); id != nil {
				ids = append(ids, idString(id))
			} else {
				words = append(words, t)
			}
		}
		var identifiers []string
		for _, t := range strings.Fields(get("identifier")) {
			if id := pubid.Cast(t, true); id != nil {
				identifiers = append(identifiers, idString(id))
			} else {
				identifiers = append(identifiers, t)
			}
		}
		identifiers = append(identifiers, ids...)
		for k, v := range map[string][]string{"q": words, "identifier": identifiers} {
			if len(v) > 0 {
				if _, ok := result[k]; !ok {
					order = append(order, k)
				}
				result[k] = entry{vals: []string{strings.Join(v, " ")}}
			} else {
				delete(result, k)
			}
		}
	}
	// Publisher-only searches: add every format.
	if _, ok := result["publisher"]; ok {
		only := true
		for k := range result {
			if !slices.Contains(nonPublisherSearch, k) {
				only = false
			}
		}
		if only {
			result["format"] = entry{vals: append([]string{}, c.Formats...), multi: true}
		}
	}
	// Sort and search-after rules.
	sortValue := get("sort")
	if sortValue == DefaultSort {
		delete(result, "sort")
		sortValue = ""
	}
	if sortValue != "" {
		delete(result, "from")
	} else {
		delete(result, "searchAfterId")
		delete(result, "searchAfterValue")
	}
	q := url.Values{}
	for k, e := range result {
		vals := append([]string{}, e.vals...)
		slices.Sort(vals)
		q[k] = slices.Compact(vals)
	}
	return q
}

// idString is the identifier term sent to the index (OCLC numbers without
// leading zeros).
func idString(id *pubid.ID) string {
	if id.Type == pubid.OCLC {
		return reOCLCZeros.ReplaceAllString(id.String(), ":")
	}
	return id.String()
}

// GetRecords is SearchService::Action::Records#get_records.
func (c *Client) GetRecords(ctx context.Context, opt *web.Params) *Result {
	return c.get(ctx, c.Query(opt))
}

// GetRecord is SearchService::Action::Records#get_record: the Search API
// has no record lookup, so as in Rails the call is a keyword search ("RWL"
// in every format) filtered to the requested record id.
func (c *Client) GetRecord(ctx context.Context, recordID string) (*rec.Record, *Error) {
	q := url.Values{"q": {"RWL"}, "recordId": {recordID}, "format": append([]string{}, c.Formats...)}
	slices.Sort(q["format"])
	res := c.get(ctx, q)
	if res.Err != nil {
		return nil, res.Err
	}
	for _, r := range res.Records {
		if r.RecordID() == recordID {
			return r, nil
		}
	}
	return nil, nil
}

func (c *Client) get(ctx context.Context, q url.Values) *Result {
	if c.BaseURL == "" {
		return &Result{Err: &Error{Kind: ErrConnect, Err: errors.New("EMMA_INDEX_URL is not configured")}}
	}
	u := c.BaseURL + "/search"
	if enc := q.Encode(); enc != "" {
		u += "?" + enc
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return &Result{Err: &Error{Kind: ErrRequest, Err: err}}
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		kind := ErrConnect
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() || errors.Is(err, context.DeadlineExceeded) {
			kind = ErrTimeout
		}
		return &Result{Err: &Error{Kind: kind, Err: err}}
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256<<20))
	if err != nil {
		return &Result{Err: &Error{Kind: ErrConnect, Err: err}}
	}
	switch {
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return &Result{Err: &Error{Kind: ErrRedirect, Status: resp.StatusCode}}
	case resp.StatusCode != http.StatusOK:
		var env struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(body, &env)
		return &Result{Err: &Error{Kind: ErrResponse, Status: resp.StatusCode, Detail: env.Message,
			Err: fmt.Errorf("status %d", resp.StatusCode)}}
	}
	recs, err := rec.DecodeRecords(body)
	if err != nil {
		return &Result{Err: &Error{Kind: ErrParse, Status: resp.StatusCode, Err: err}}
	}
	for _, r := range recs {
		c.Repos.Normalize(r)
	}
	return &Result{Records: recs}
}

// Status is SearchService::Status#active_status: a sample search must
// return at least two records.
func (c *Client) Status(ctx context.Context) (bool, string) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res := c.GetRecords(ctx, web.NewParams().Set("q", "interdimensional"))
	if res.Err != nil {
		return false, res.Err.Error()
	}
	return len(res.Records) >= 2, ""
}
