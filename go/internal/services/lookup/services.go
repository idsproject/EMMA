package lookup

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/records/pubid"
	rec "github.com/idsproject/emma/internal/records/search"
)

// DefaultTimeout is LookupService::DEFAULT_TIMEOUT (2 x the 3 second
// service timeout): the deadline of a whole lookup.
const DefaultTimeout = 6 * time.Second

// Response is LookupService::Response: the result of one service.
type Response struct {
	Service    string
	Duration   float64
	Status     string // "completed" or "failed"
	Data       *Data
	Diagnostic any
	// Err is the failure (LookupJob records it as the job error).
	Err error
}

// Count is the number of result items.
func (r *Response) Count() int {
	if r.Data == nil {
		return 0
	}
	return r.Data.Count()
}

// Hash is the response as the worker job sends it: service, duration,
// status, count, data {items}.
func (r *Response) Hash() *rec.Map {
	m := rec.NewMap().Set("service", r.Service).Set("duration", r.Duration).Set("status", r.Status)
	if r.Data != nil {
		m.Set("count", r.Count()).Set("data", rec.NewMap().Set("items", r.Data.Items()))
	}
	return m
}

// Service is a remote lookup service (LookupService::RemoteService).
type Service struct {
	// Key is the service key (world_cat, google_books, crossref).
	Key      string
	Name     string
	Endpoint string
	APIKey   string
	// Version is the API version path segment (Google Books "v1").
	Version  string
	Types    []string
	Priority int
	Timeout  time.Duration
	// Mailto is the contact address Crossref asks callers to send.
	Mailto string
	HTTP   *http.Client
}

// Registry holds the enabled services in service_table order.
type Registry struct {
	Services []*Service
}

// Options are the per-service flags and keys.
type Options struct {
	WorldCat, GoogleBooks, Crossref bool
	Keys                            map[string]string // service key => API key
	Mailto                          string
	HTTP                            *http.Client
}

// Load builds the registry from en.emma.service.lookup, keeping only the
// services whose flag is on.
func Load(store *i18n.Store, o Options) *Registry {
	enabled := map[string]bool{"world_cat": o.WorldCat, "google_books": o.GoogleBooks, "crossref": o.Crossref}
	r := &Registry{}
	for _, key := range []string{"crossref", "google_books", "world_cat"} {
		if !enabled[key] {
			continue
		}
		cfg := store.ConfigSection("service", "lookup", key)
		s := &Service{Key: key, Types: []string{}, Priority: 100, Timeout: 3 * time.Second, HTTP: o.HTTP, Mailto: o.Mailto}
		s.Name, _ = cfg["name"].(string)
		s.Endpoint, _ = cfg["endpoint"].(string)
		s.Version, _ = cfg["api_version"].(string)
		s.APIKey = o.Keys[key]
		if l, ok := cfg["types"].([]any); ok {
			for _, t := range l {
				s.Types = append(s.Types, fmt.Sprint(t))
			}
		}
		if p, ok := cfg["priority"].(int); ok && p > 0 {
			s.Priority = p
		}
		if t, ok := cfg["timeout"].(int); ok && t > 0 {
			s.Timeout = time.Duration(t) * time.Second
		}
		if s.HTTP == nil {
			s.HTTP = &http.Client{}
		}
		r.Services = append(r.Services, s)
	}
	sort.SliceStable(r.Services, func(a, b int) bool {
		x, y := r.Services[a], r.Services[b]
		if x.Priority != y.Priority {
			return x.Priority < y.Priority
		}
		if len(x.Types) != len(y.Types) {
			return len(x.Types) > len(y.Types)
		}
		return x.Name < y.Name
	})
	return r
}

// Enabled reports whether any service is on.
func (r *Registry) Enabled() bool { return r != nil && len(r.Services) > 0 }

// For is LookupService.services_for: the services handling the request's
// identifier types (all services without identifiers).
func (r *Registry) For(req *Request) []*Service {
	if r == nil {
		return nil
	}
	types := req.IDTypes()
	var out []*Service
	for _, s := range r.Services {
		if len(types) == 0 || slices.ContainsFunc(types, func(t string) bool { return slices.Contains(s.Types, t) }) {
			out = append(out, s)
		}
	}
	return out
}

// Get returns a service by key.
func (r *Registry) Get(key string) *Service {
	if r == nil {
		return nil
	}
	for _, s := range r.Services {
		if s.Key == key {
			return s
		}
	}
	return nil
}

// Lookup is RemoteService#lookup_metadata(request, extended: true).
func (s *Service) Lookup(ctx context.Context, req *Request) *Response {
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	var items []Item
	var diag any
	var err error
	switch s.Key {
	case "world_cat":
		items, diag, err = s.worldCat(ctx, req)
	case "google_books":
		items, diag, err = s.googleBooks(ctx, req)
	case "crossref":
		items, diag, err = s.crossref(ctx, req)
	default:
		err = fmt.Errorf("%w: %s", ErrUnknownService, s.Key)
	}
	r := &Response{Service: s.Key, Duration: roundSeconds(time.Since(start))}
	if err != nil {
		r.Status, r.Err = "failed", err
		return r
	}
	r.Status, r.Data, r.Diagnostic = "completed", NewData(items), diag
	return r
}

func roundSeconds(d time.Duration) float64 {
	return float64(d.Milliseconds()/10) / 100
}

func (s *Service) get(ctx context.Context, path string, q url.Values) ([]byte, error) {
	u := strings.TrimSuffix(s.Endpoint, "/")
	if s.Version != "" {
		u += "/" + s.Version
	}
	u += "/" + strings.TrimPrefix(path, "/")
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.Key, err)
	}
	resp, err := s.HTTP.Do(hr)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.Key, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.Key, err)
	}
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("%w: %s: HTTP %d", ErrService, s.Key, resp.StatusCode)
	}
	return body, nil
}

// ===========================================================================
// WorldCat (LookupService::WorldCat, SRU with the Dublin Core schema)
// ===========================================================================

var worldCatID = map[string]string{"isbn": "bn", "issn": "in", "oclc": "no", "lccn": "dn"}

var worldCatQuery = map[string]string{
	"author": "au", "isbn": "bn", "issn": "in", "keyword": "kw", "lccn": "dn", "oclc": "no", "publisher": "pb",
	"subject": "su", "title": "ti", "name": "pn", "series": "se", "number": "sn", "place": "pl", "notes": "nt",
}

var worldCatLimit = map[string]string{
	"dewey": "dd", "dlc": "pc", "doc_type": "dt", "lang_code": "la", "lang": "ln", "group": "cg", "holdings": "li",
	"type": "mt", "odl": "on", "year": "yr",
}

var rePunct = regexp.MustCompile(`[[:punct:]]`)

// worldCatName is Terms#fix_name: "Last, First".
func worldCatName(v string) string {
	v = reAuthorDate.ReplaceAllString(strings.TrimSpace(v), "")
	var names []string
	if m := regexp.MustCompile(`^([^\s,]+)\s*,\s*(.*)$`).FindStringSubmatch(v); m != nil {
		names = []string{m[1], m[2]}
	} else if m := regexp.MustCompile(`^(.+)\s+([^\s]+)$`).FindStringSubmatch(v); m != nil {
		names = []string{m[2], m[1]}
	} else {
		names = []string{v}
	}
	var out []string
	for _, n := range names {
		if n = strings.Join(strings.Fields(rePunct.ReplaceAllString(n, " ")), " "); n != "" {
			out = append(out, n)
		}
	}
	return strings.Join(out, ", ")
}

type cqlGroup struct {
	codes  []string
	values map[string][]string
}

func (g *cqlGroup) add(code, value string) {
	if g.values == nil {
		g.values = map[string][]string{}
	}
	if value = strings.TrimSpace(value); code == "" || value == "" {
		return
	}
	if _, ok := g.values[code]; !ok {
		g.codes = append(g.codes, code)
	}
	if !slices.Contains(g.values[code], value) {
		g.values[code] = append(g.values[code], value)
	}
}

func (g *cqlGroup) parts() []string {
	var out []string
	for _, code := range g.codes {
		var p []string
		for _, v := range g.values[code] {
			if code == "au" {
				v = worldCatName(v)
			}
			op := "="
			if strings.Contains(v, " ") {
				op = "exact"
			}
			p = append(p, fmt.Sprintf(`srw.%s %s "%s"`, code, op, v))
		}
		out = append(out, strings.Join(p, " OR "))
	}
	return out
}

// WorldCatQuery is the CQL query of get_sru_records.
func WorldCatQuery(req *Request) string {
	var ids, query, limit cqlGroup
	for _, id := range req.IDs {
		ids.add(worldCatID[string(id.Type)], id.Value)
	}
	for _, t := range req.Query {
		p, v := split(t)
		if c := worldCatQuery[p]; c != "" {
			query.add(c, v)
		} else {
			query.add("kw", v)
		}
	}
	for _, t := range req.Limit {
		p, v := split(t)
		limit.add(worldCatLimit[p], v)
	}
	if len(ids.codes) == 0 && len(limit.values["la"]) == 0 {
		limit.add("la", "eng")
	}
	var groups []string
	if p := ids.parts(); len(p) > 0 {
		groups = append(groups, strings.Join(p, " OR "))
	}
	if p := query.parts(); len(p) > 0 {
		groups = append(groups, strings.Join(p, " AND "))
	}
	if p := limit.parts(); len(p) > 0 {
		groups = append(groups, strings.Join(p, " AND "))
	}
	return strings.Join(groups, " AND ")
}

type sruResponse struct {
	Records []struct {
		Data struct {
			DC struct {
				Title       []string `xml:"title"`
				Creator     []string `xml:"creator"`
				Date        []string `xml:"date"`
				Description []string `xml:"description"`
				Identifier  []string `xml:"identifier"`
				Language    []string `xml:"language"`
				Publisher   []string `xml:"publisher"`
				Subject     []string `xml:"subject"`
				Type        []string `xml:"type"`
				RecordID    []string `xml:"recordIdentifier"`
			} `xml:"oclcdcs"`
		} `xml:"recordData"`
	} `xml:"records>record"`
}

var reYear = regexp.MustCompile(`\b(\d{4})\b`)

func (s *Service) worldCat(ctx context.Context, req *Request) ([]Item, any, error) {
	q := url.Values{"query": {WorldCatQuery(req)}, "recordSchema": {"info:srw/schema/1/dc"}}
	if s.APIKey != "" {
		q.Set("wskey", s.APIKey)
	}
	body, err := s.get(ctx, "catalog/search/worldcat/sru", q)
	if err != nil {
		return nil, nil, err
	}
	var sru sruResponse
	if err := xml.Unmarshal(body, &sru); err != nil {
		return nil, nil, fmt.Errorf("world_cat: %w", err)
	}
	var items []Item
	for _, r := range sru.Records {
		dc := r.Data.DC
		if len(req.IDs) == 0 && len(dc.Type) > 0 && strings.EqualFold(dc.Type[0], "image") {
			continue
		}
		it := Item{}
		if len(dc.Title) > 0 {
			it.set("dc_title", dc.Title[0])
		}
		it.set("dc_creator", dc.Creator)
		var ids []string
		for _, v := range dc.Identifier {
			if id := pubid.Cast(strings.TrimPrefix(strings.TrimPrefix(v, "urn:ISBN:"), "urn:ISSN:"), false); id != nil {
				ids = append(ids, id.String())
			}
		}
		for _, v := range dc.RecordID {
			if id := pubid.Cast("oclc:"+v, false); id != nil {
				ids = append(ids, id.String())
			}
		}
		for _, id := range req.IDs {
			if (id.Type == pubid.ISBN || id.Type == pubid.LCCN) && !slices.Contains(ids, id.String()) && len(ids) == 0 {
				ids = append(ids, id.String())
			}
		}
		it.set("dc_identifier", ids)
		it.set("dc_subject", dc.Subject)
		it.set("dc_language", dc.Language)
		if len(dc.Publisher) > 0 {
			it.set("dc_publisher", dc.Publisher[0])
		}
		it.set("dc_description", dc.Description)
		for _, d := range dc.Date {
			if m := reYear.FindStringSubmatch(d); m != nil {
				it.set("dcterms_dateCopyright", m[1])
				break
			}
		}
		items = append(items, it)
	}
	return items, json.RawMessage(mustJSON(sru)), nil
}

// ===========================================================================
// Google Books (LookupService::GoogleBooks, volumes)
// ===========================================================================

var googlePrefix = map[string]string{
	"author": "inauthor", "title": "intitle", "publisher": "inpublisher", "subject": "subject",
	"isbn": "isbn", "lccn": "lccn", "oclc": "oclc",
}

// GoogleQuery is the q parameter of get_volumes.
func GoogleQuery(req *Request) string {
	var parts []string
	for _, id := range req.IDs {
		parts = append(parts, string(id.Type)+":"+id.Value)
	}
	for _, t := range append(append([]string{}, req.Query...), req.Limit...) {
		p, v := split(t)
		if g := googlePrefix[p]; g != "" {
			parts = append(parts, g+":"+v)
		} else {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, " ")
}

type googleList struct {
	Items []struct {
		VolumeInfo struct {
			Title       string   `json:"title"`
			Subtitle    string   `json:"subtitle"`
			Authors     []string `json:"authors"`
			Publisher   string   `json:"publisher"`
			Published   string   `json:"publishedDate"`
			Description string   `json:"description"`
			Categories  []string `json:"categories"`
			Language    string   `json:"language"`
			Identifiers []struct {
				Type       string `json:"type"`
				Identifier string `json:"identifier"`
			} `json:"industryIdentifiers"`
		} `json:"volumeInfo"`
	} `json:"items"`
}

func (s *Service) googleBooks(ctx context.Context, req *Request) ([]Item, any, error) {
	q := url.Values{"q": {GoogleQuery(req)}, "prettyPrint": {"false"}}
	if len(req.IDs) == 0 {
		q.Set("langRestrict", "en")
	}
	if s.APIKey != "" {
		q.Set("api_key", s.APIKey)
	}
	body, err := s.get(ctx, "volumes", q)
	if err != nil {
		return nil, nil, err
	}
	var list googleList
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, nil, fmt.Errorf("google_books: %w", err)
	}
	var items []Item
	for _, v := range list.Items {
		vi := v.VolumeInfo
		it := Item{}
		title := vi.Title
		if vi.Subtitle != "" {
			title += ": " + vi.Subtitle
		}
		it.set("dc_title", title)
		it.set("dc_creator", vi.Authors)
		var ids []string
		for _, id := range vi.Identifiers {
			typ := strings.ToLower(id.Type)
			switch {
			case strings.HasPrefix(typ, "isbn"):
				typ = "isbn"
			case typ == "other":
				p, val, ok := strings.Cut(id.Identifier, ":")
				if !ok {
					continue
				}
				typ, id.Identifier = strings.ToLower(p), val
			}
			if x := pubid.Cast(typ+":"+id.Identifier, false); x != nil {
				ids = append(ids, x.String())
			}
		}
		sort.SliceStable(ids, func(a, b int) bool { return len(ids[a]) > len(ids[b]) })
		it.set("dc_identifier", ids)
		it.set("dc_subject", vi.Categories)
		if vi.Language != "" {
			it.set("dc_language", []string{vi.Language})
		}
		it.set("dc_publisher", vi.Publisher)
		if vi.Description != "" {
			it.set("dc_description", []string{vi.Description})
		}
		pubDate(it, vi.Published)
		items = append(items, it)
	}
	return items, json.RawMessage(body), nil
}

// pubDate sets emma_publicationDate (full dates) and dcterms_dateCopyright
// (the year).
func pubDate(it Item, d string) {
	d = strings.TrimSpace(d)
	if len(d) >= 4 {
		if _, err := strconv.Atoi(d[:4]); err == nil {
			it.set("dcterms_dateCopyright", d[:4])
		}
	}
	if _, err := time.Parse("2006-01-02", d); err == nil {
		it.set("emma_publicationDate", d)
	}
}

// ===========================================================================
// Crossref (LookupService::Crossref, works)
// ===========================================================================

var crossrefQuery = map[string]string{
	"author": "query.author", "title": "query.bibliographic", "publisher": "query.publisher-name",
	"keyword": "query", "subject": "query",
}

type crossrefWork struct {
	Title     []string `json:"title"`
	Subtitle  []string `json:"subtitle"`
	DOI       string   `json:"DOI"`
	ISBN      []string `json:"ISBN"`
	ISSN      []string `json:"ISSN"`
	Subject   []string `json:"subject"`
	Language  string   `json:"language"`
	Publisher string   `json:"publisher"`
	Container []string `json:"container-title"`
	Volume    string   `json:"volume"`
	Issue     string   `json:"issue"`
	Type      string   `json:"type"`
	Author    []struct {
		Given  string `json:"given"`
		Family string `json:"family"`
		Name   string `json:"name"`
	} `json:"author"`
	Published struct {
		Parts [][]int `json:"date-parts"`
	} `json:"published"`
}

func (s *Service) crossref(ctx context.Context, req *Request) ([]Item, any, error) {
	q := url.Values{}
	if s.Mailto != "" {
		q.Set("mailto", s.Mailto)
	}
	if s.APIKey != "" {
		q.Set("api_key", s.APIKey)
	}
	var path string
	var dois []string
	var filters []string
	for _, id := range req.IDs {
		if id.Type == pubid.DOI {
			dois = append(dois, id.Value)
		} else {
			filters = append(filters, id.Value)
		}
	}
	if len(dois) == 1 && len(filters) == 0 && len(req.Query) == 0 {
		path = "works/" + url.PathEscape(dois[0])
	} else {
		path = "works"
		for _, t := range req.Query {
			p, v := split(t)
			k := crossrefQuery[p]
			if k == "" {
				k = "query"
			}
			q.Add(k, v)
		}
		filters = append(dois, filters...)
		if len(filters) > 0 {
			q.Set("filter", strings.Join(filters, ","))
		}
	}
	body, err := s.get(ctx, path, q)
	if err != nil {
		return nil, nil, err
	}
	var msg struct {
		Message json.RawMessage `json:"message"`
	}
	if err := json.Unmarshal(body, &msg); err != nil {
		return nil, nil, fmt.Errorf("crossref: %w", err)
	}
	var works []crossrefWork
	var list struct {
		Items []crossrefWork `json:"items"`
	}
	if err := json.Unmarshal(msg.Message, &list); err == nil && list.Items != nil {
		works = list.Items
	} else {
		var w crossrefWork
		if err := json.Unmarshal(msg.Message, &w); err != nil {
			return nil, nil, fmt.Errorf("crossref: %w", err)
		}
		works = []crossrefWork{w}
	}
	var items []Item
	for _, w := range works {
		it := Item{}
		title := strings.Join(w.Title, " ")
		if len(w.Subtitle) > 0 {
			title += ": " + strings.Join(w.Subtitle, " ")
		}
		it.set("dc_title", title)
		var creators []string
		for _, a := range w.Author {
			n := strings.TrimSpace(a.Given + " " + a.Family)
			if n == "" {
				n = a.Name
			}
			creators = append(creators, n)
		}
		it.set("dc_creator", creators)
		var ids []string
		if w.DOI != "" {
			ids = append(ids, "doi:"+w.DOI)
		}
		for _, v := range w.ISBN {
			if x := pubid.Cast("isbn:"+v, false); x != nil {
				ids = append(ids, x.String())
			}
		}
		it.set("dc_identifier", ids)
		it.set("dc_subject", w.Subject)
		if w.Language != "" {
			it.set("dc_language", []string{w.Language})
		}
		it.set("dc_publisher", w.Publisher)
		if len(w.Container) > 0 {
			it.set("bib_series", w.Container[0])
			if strings.HasPrefix(w.Type, "journal") {
				it.set("bib_seriesType", "journal")
			}
		}
		var pos []string
		if w.Volume != "" {
			pos = append(pos, "vol. "+w.Volume)
		}
		if w.Issue != "" {
			pos = append(pos, "no. "+w.Issue)
		}
		it.set("bib_seriesPosition", strings.Join(pos, ", "))
		if len(w.Published.Parts) > 0 && len(w.Published.Parts[0]) > 0 {
			p := w.Published.Parts[0]
			it.set("dcterms_dateCopyright", strconv.Itoa(p[0]))
			if len(p) == 3 {
				it.set("emma_publicationDate", fmt.Sprintf("%04d-%02d-%02d", p[0], p[1], p[2]))
			}
		}
		items = append(items, it)
	}
	return items, json.RawMessage(body), nil
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("null")
	}
	return b
}
