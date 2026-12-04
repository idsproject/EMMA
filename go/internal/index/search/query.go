// Package search defines the EMMA Unified Search query (the GET /search
// parameters built by SearchService::Action::Records#get_records and
// SearchService::Common#get_parameters) and the storage Backend interface
// behind the Search and Ingest APIs, so that an OpenSearch backend can be
// added later beside the PostgreSQL one (section 4d.2).
package search

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/idsproject/emma/internal/index/schema"
)

// ErrBadParam is the base error for an invalid search parameter (HTTP 400).
var ErrBadParam = errors.New("bad query parameter")

// Search sort values (SearchSort, config/locales/type/search.en.yml).
// [SortRelevance] is expressed as "no sort".
const (
	SortRelevance           = "relevance"
	SortTitle               = "title"
	SortPublicationDate     = "publicationDate"
	SortSortDate            = "sortDate"
	SortLastRemediationDate = "lastRemediationDate"
)

// Search group values (SearchGroup).
const (
	GroupTitleID            = "emma_titleId"
	GroupRepositoryRecordID = "emma_repositoryRecordId"
)

// Paging limits.
const (
	DefaultSize = 100
	MaxSize     = 1000
	// MaxWindow is the limit on from + size ("Limited to 10,000 total
	// results").
	MaxWindow = 10000
	// MaxGroups is the page size limit when grouping ("Result page size will
	// automatically be limited to 10 maximum").
	MaxGroups = 10
)

// Query is a parsed GET /search request.
type Query struct {
	// Search terms; when two or more are supplied the search is the logical
	// AND of them.
	Q           string
	Creator     string
	Title       string
	Publisher   string
	Identifiers []string // logical OR

	// Multi-select filters (logical OR within each).
	Formats        []string
	FormatFeatures []string
	A11yFeatures   []string
	Collections    []string

	// Single-value filters.
	FormatVersion string
	Repository    string

	// Range filters: on or after the given IsoDay ("YYYY-MM-DD").
	LastRemediationDate string
	PublicationDate     string
	SortDate            string

	// Sort is "" for relevance.
	Sort string

	// Keyset paging for sorted results.
	SearchAfterID    string
	SearchAfterValue string
	SearchAfter      bool

	Size int
	From int

	// Group is "" or a [GroupTitleID] / [GroupRepositoryRecordID].
	Group string
}

// HasTerms reports whether the query has a full-text term (q, creator,
// title or publisher).
func (q *Query) HasTerms() bool {
	return q.Q != "" || q.Creator != "" || q.Title != "" || q.Publisher != ""
}

func bad(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrBadParam, fmt.Sprintf(format, args...))
}

// single returns the value of a single-valued text parameter. As the Rails
// client quotes arrays for non-multi parameters, repeated values are joined
// with spaces.
func single(values url.Values, key string) string {
	var parts []string
	for _, v := range values[key] {
		if v = strings.TrimSpace(v); v != "" {
			parts = append(parts, v)
		}
	}
	return strings.Join(parts, " ")
}

// singleEnum returns a single-valued parameter that must be one value.
func singleEnum(values url.Values, key string) (string, error) {
	var got []string
	for _, v := range values[key] {
		if v = strings.TrimSpace(v); v != "" && !slices.Contains(got, v) {
			got = append(got, v)
		}
	}
	switch len(got) {
	case 0:
		return "", nil
	case 1:
		return got[0], nil
	}
	return "", bad("%s: only one value allowed", key)
}

// multi returns the values of a multi-select parameter: repeated keys
// (Faraday::FlatParamsEncoder) and comma-separated values are both accepted.
func multi(values url.Values, key string) []string {
	var out []string
	for _, v := range values[key] {
		for part := range strings.SplitSeq(v, ",") {
			if part = strings.TrimSpace(part); part != "" && !slices.Contains(out, part) {
				out = append(out, part)
			}
		}
	}
	return out
}

func multiEnum(values url.Values, key, enum string, enums *schema.Enums) ([]string, error) {
	vals := multi(values, key)
	for _, v := range vals {
		if !enums.Valid(enum, v) {
			return nil, bad("%s: invalid value %q", key, v)
		}
	}
	return vals, nil
}

func day(values url.Values, key string) (string, error) {
	v, err := singleEnum(values, key)
	if err != nil || v == "" {
		return "", err
	}
	d, ok := schema.ParseDay(v)
	if !ok || len(v) != len(d) {
		return "", bad("%s: %q is not a date (YYYY-MM-DD)", key, v)
	}
	return d, nil
}

func integer(values url.Values, key string, def, low, high int) (int, error) {
	v, err := singleEnum(values, key)
	if err != nil {
		return 0, err
	}
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < low || n > high {
		return 0, bad("%s: %q must be an integer from %d to %d", key, v, low, high)
	}
	return n, nil
}

// ParseQuery interprets the GET /search parameters. Unknown parameters are
// ignored. It returns an error wrapping [ErrBadParam] for invalid values or
// combinations, which the API reports with HTTP 400.
func ParseQuery(values url.Values, enums *schema.Enums) (*Query, error) {
	q := &Query{
		Q:             single(values, "q"),
		Creator:       single(values, "creator"),
		Title:         single(values, "title"),
		Publisher:     single(values, "publisher"),
		FormatVersion: single(values, "formatVersion"),
		Collections:   multi(values, "collection"),
	}
	for _, v := range values["identifier"] {
		for term := range strings.FieldsSeq(v) {
			if !slices.Contains(q.Identifiers, term) {
				q.Identifiers = append(q.Identifiers, term)
			}
		}
	}

	var err error
	if q.Formats, err = multiEnum(values, "format", schema.EnumDublinCoreFormat, enums); err != nil {
		return nil, err
	}
	if q.FormatFeatures, err = multiEnum(values, "formatFeature", schema.EnumFormatFeature, enums); err != nil {
		return nil, err
	}
	if q.A11yFeatures, err = multiEnum(values, "accessibilityFeature", schema.EnumA11yFeature, enums); err != nil {
		return nil, err
	}
	if q.Repository, err = singleEnum(values, "repository"); err != nil {
		return nil, err
	}
	if q.Repository != "" && !enums.Valid(schema.EnumEmmaRepository, q.Repository) {
		return nil, bad("repository: invalid value %q", q.Repository)
	}
	if q.LastRemediationDate, err = day(values, "lastRemediationDate"); err != nil {
		return nil, err
	}
	if q.PublicationDate, err = day(values, "publicationDate"); err != nil {
		return nil, err
	}
	if q.SortDate, err = day(values, "sortDate"); err != nil {
		return nil, err
	}

	if q.Sort, err = singleEnum(values, "sort"); err != nil {
		return nil, err
	}
	if q.Sort != "" && !enums.Valid(schema.EnumSearchSort, q.Sort) {
		return nil, bad("sort: invalid value %q", q.Sort)
	}
	if q.Sort == SortRelevance {
		q.Sort = ""
	}

	if q.Size, err = integer(values, "size", DefaultSize, 1, MaxSize); err != nil {
		return nil, err
	}
	if q.From, err = integer(values, "from", 0, 0, MaxWindow); err != nil {
		return nil, err
	}
	if q.From+q.Size > MaxWindow {
		return nil, bad("from + size must not exceed %d", MaxWindow)
	}

	_, hasID := values["searchAfterId"]
	_, hasValue := values["searchAfterValue"]
	if hasID || hasValue {
		if q.Sort == "" {
			return nil, bad("searchAfterId/searchAfterValue: invalid for default (relevance) sort")
		}
		if !hasID || !hasValue {
			return nil, bad("searchAfterId and searchAfterValue must be given together")
		}
		q.SearchAfter = true
		q.SearchAfterID = strings.TrimSpace(values.Get("searchAfterId"))
		q.SearchAfterValue = strings.TrimSpace(values.Get("searchAfterValue"))
		if q.SearchAfterID == "" {
			return nil, bad("searchAfterId must not be blank")
		}
		if q.Sort != SortTitle && q.SearchAfterValue != "" {
			d, ok := schema.ParseDay(q.SearchAfterValue)
			if !ok {
				return nil, bad("searchAfterValue: %q is not a date (YYYY-MM-DD)", q.SearchAfterValue)
			}
			q.SearchAfterValue = d
		}
	}

	groups, err := multiEnum(values, "group", schema.EnumSearchGroup, enums)
	if err != nil {
		return nil, err
	}
	switch len(groups) {
	case 0:
	case 1:
		q.Group = groups[0]
	default:
		return nil, bad("group: only one value allowed")
	}
	if q.Group != "" && q.Sort != "" {
		return nil, bad("group: cannot be combined with sort %q", q.Sort)
	}

	// The index does not accept a search comprised of publisher terms alone
	// (see SearchService::Common#get_parameters).
	searchOrFormat := q.Q != "" || q.Creator != "" || q.Title != "" || len(q.Identifiers) > 0 ||
		len(q.Formats) > 0 || len(q.FormatFeatures) > 0 || len(q.A11yFeatures) > 0
	if q.Publisher != "" && !searchOrFormat {
		return nil, bad("publisher: a publisher search must be combined with identifier, title, creator, " +
			"q, format, formatFeature or accessibilityFeature")
	}
	filtered := q.Repository != "" || len(q.Collections) > 0 || q.FormatVersion != "" ||
		q.LastRemediationDate != "" || q.PublicationDate != "" || q.SortDate != ""
	if !searchOrFormat && !filtered {
		return nil, bad("at least one search term or filter is required")
	}
	return q, nil
}

// SortValue returns the value of the sort field for r, as the Rails
// SearchPaginator sends it back in searchAfterValue.
func SortValue(sort string, r *schema.Record) string {
	switch sort {
	case SortTitle:
		return r.Title
	case SortPublicationDate:
		return r.PublicationDate
	case SortSortDate:
		return r.SortDate
	case SortLastRemediationDate:
		return schema.LastRemediationDate(r)
	}
	return ""
}
