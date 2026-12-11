// Package lookup translates LookupService (app/services/lookup_service/**
// and app/records/lookup/**): bibliographic metadata lookup through
// WorldCat, Google Books and Crossref for the bulk manifest grid and the
// entry form's Lookup button.
//
// Each service has its own feature flag (WORLDCAT_ENABLED, GOOGLE_ENABLED,
// CROSSREF_ENABLED, all false by default) and API key (WORLDCAT_API_KEY,
// GOOGLE_API_KEY, CROSSREF_API_KEY). TODO(Q5): which services IDS Network
// enables, and their keys.
package lookup

import (
	"regexp"
	"slices"
	"strings"

	"github.com/idsproject/emma/internal/records/pubid"
	rec "github.com/idsproject/emma/internal/records/search"
)

// DefaultQuery is LookupService::Request::DEFAULT_QUERY.
const DefaultQuery = "keyword"

// Request is LookupService::Request: identifiers, query terms and limits,
// each "prefix:value".
type Request struct {
	IDs   []*pubid.ID
	Query []string
	Limit []string
}

var (
	reQuoted     = regexp.MustCompile(`^(["'])\s*(.*)\s*(["'])$`)
	rePrefix     = regexp.MustCompile(`^([^:]+)\s*:\s*`)
	reAuthorDate = regexp.MustCompile(`\s*,?\s*(\[.*\]|\(.*\)|\d+.*\d+|\d+-?)$`)
	reIDSplit    = regexp.MustCompile(`[ \t]*[,;\n]+[ \t]*`)
)

func unquote(v string) string {
	if m := reQuoted.FindStringSubmatch(v); m != nil && m[1] == m[3] {
		return m[2]
	}
	return v
}

// FixTerm is LookupService::Request#fix_term: "prefix:value" with the
// prefix lowercased (default "keyword"), quotes removed and (for author
// terms) trailing dates removed.
func FixTerm(term string, author bool) string {
	v := unquote(strings.TrimSpace(term))
	prefix := DefaultQuery
	if m := rePrefix.FindStringSubmatch(v); m != nil {
		v = v[len(m[0]):]
		if p := strings.ToLower(strings.TrimSpace(m[1])); p != "" {
			prefix = p
		}
	}
	v = unquote(v)
	if author {
		v = reAuthorDate.ReplaceAllString(v, "")
	}
	return prefix + ":" + v
}

// NewRequest is LookupService::Request.new({ids:, query:, limit:}).
func NewRequest(ids, query, limit []string) *Request {
	r := &Request{}
	for _, t := range ids {
		for _, part := range reIDSplit.Split(FixTerm(t, false), -1) {
			if strings.TrimSpace(part) == "" {
				continue
			}
			if id := pubid.Cast(part, true); id != nil {
				r.IDs = append(r.IDs, id)
			}
		}
	}
	for _, t := range query {
		r.Query = append(r.Query, FixTerm(t, strings.HasPrefix(t, "author:")))
	}
	for _, t := range limit {
		r.Limit = append(r.Limit, FixTerm(t, strings.HasPrefix(t, "author:")))
	}
	return r
}

// IDStrings are the identifiers as "type:value".
func (r *Request) IDStrings() []string {
	out := []string{}
	for _, id := range r.IDs {
		out = append(out, id.String())
	}
	return out
}

// IDTypes is id_types.
func (r *Request) IDTypes() []string {
	var out []string
	for _, id := range r.IDs {
		if t := string(id.Type); !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

// Terms are every term as text.
func (r *Request) Terms() []string {
	return append(append(r.IDStrings(), r.Query...), r.Limit...)
}

// Hash is LookupService::Request#to_h: {request: {ids, query, limit}}.
func (r *Request) Hash() *rec.Map {
	q, l := r.Query, r.Limit
	if q == nil {
		q = []string{}
	}
	if l == nil {
		l = []string{}
	}
	return rec.NewMap().Set("request", rec.NewMap().Set("ids", r.IDStrings()).Set("query", q).Set("limit", l))
}

// split is "prefix:value" -> (prefix, value).
func split(term string) (string, string) {
	p, v, ok := strings.Cut(term, ":")
	if !ok {
		return "", term
	}
	return p, v
}
