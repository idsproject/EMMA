package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/idsproject/emma/internal/data/dbgen"
)

// SearchCall is one search_calls row.
type SearchCall = dbgen.SearchCall

// SearchCallModel is the data access for search_calls (SearchCall).
type SearchCallModel struct {
	DB *pgxpool.Pool
}

// SearchCallColumns are SearchCall::JSON_COLUMNS.
var SearchCallColumns = []string{"result", "query", "sort", "filter", "page"}

// SearchCallParameters is SearchCall::PARAMETER_MAP: each URL parameter
// accepted by SearchCall#map_parameters and the JSON column and key it is
// stored under (as built from JSON_COLUMN_CONFIG and the search filter
// menus).
var SearchCallParameters = map[string][2]string{
	"a11y_feature": {"filter", "a11y_feature"}, "accessibilityFeature": {"filter", "a11y_feature"},
	"author": {"query", "creator"}, "count": {"result", "count"}, "creator": {"query", "creator"},
	"direction": {"sort", "direction"}, "filter_a11y_feature": {"filter", "a11y_feature"},
	"filter_format": {"filter", "format"}, "filter_format_feature": {"filter", "format_feature"},
	"filter_repository": {"filter", "repository"}, "filter_size": {"filter", "size"},
	"fmt": {"filter", "format"}, "format": {"filter", "format"}, "formatFeature": {"filter", "format_feature"},
	"format_feature": {"filter", "format_feature"}, "identifier": {"query", "identifier"},
	"keyword": {"query", "q"}, "limit": {"page", "limit"}, "number": {"page", "number"},
	"offset": {"page", "offset"}, "order": {"sort", "order"}, "page": {"page", "number"},
	"page_limit": {"page", "limit"}, "page_number": {"page", "number"}, "page_offset": {"page", "offset"},
	"page_start": {"page", "start"}, "publisher": {"query", "publisher"}, "q": {"query", "q"},
	"query": {"query", "q"}, "query_creator": {"query", "creator"}, "query_identifier": {"query", "identifier"},
	"query_publisher": {"query", "publisher"}, "query_q": {"query", "q"}, "query_title": {"query", "title"},
	"repository": {"filter", "repository"}, "result_count": {"result", "count"},
	"result_total": {"result", "total"}, "size": {"page", "limit"}, "sort_direction": {"sort", "direction"},
	"sort_order": {"sort", "order"}, "start": {"page", "start"}, "title": {"query", "title"},
	"total": {"result", "total"},
	// The "sort" URL parameter is the sort order (search filter "sort").
	"sort": {"sort", "order"},
}

// SearchCallParam is one URL parameter for NewSearchCall (in request order).
type SearchCallParam struct {
	Name   string
	Values []string
}

// SearchCallInput are the values recorded for a search.
type SearchCallInput struct {
	Params []SearchCallParam
	UserID *int64
	// Total is the number of results (SearchCall#get_counts).
	Total int
}

// mapParameters is SearchCall#map_parameters as intended by
// PARAMETER_MAP: each parameter is stored under its JSON column and key;
// single values are stored as strings and multiple values as arrays;
// blank values and empty columns are dropped.
func mapParameters(in SearchCallInput) map[string]map[string]any {
	cols := map[string]map[string][]string{}
	for _, p := range in.Params {
		dest, ok := SearchCallParameters[p.Name]
		if !ok {
			continue
		}
		for _, v := range p.Values {
			if strings.TrimSpace(v) == "" {
				continue
			}
			if cols[dest[0]] == nil {
				cols[dest[0]] = map[string][]string{}
			}
			cols[dest[0]][dest[1]] = append(cols[dest[0]][dest[1]], v)
		}
	}
	out := map[string]map[string]any{}
	for col, keys := range cols {
		m := map[string]any{}
		for k, vals := range keys {
			if len(vals) == 1 {
				m[k] = vals[0]
			} else {
				m[k] = vals
			}
		}
		out[col] = m
	}
	if in.Total > 0 {
		out["result"] = map[string]any{"total": in.Total}
	}
	return out
}

func jsonColumn(m map[string]any) ([]byte, error) {
	if len(m) == 0 {
		return nil, nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		vb, err := json.Marshal(m[k])
		if err != nil {
			return nil, err
		}
		b.Write(kb)
		b.WriteByte(':')
		b.Write(vb)
	}
	b.WriteByte('}')
	return []byte(b.String()), nil
}

// Create is SearchCall.create(attr) for a search.
func (m SearchCallModel) Create(ctx context.Context, in SearchCallInput) (*SearchCall, error) {
	if m.DB == nil {
		return nil, ErrNoDatabase
	}
	cols := mapParameters(in)
	args := dbgen.CreateSearchCallParams{UserID: in.UserID}
	now := time.Now().UTC()
	args.CreatedAt = &now
	var err error
	for col, dst := range map[string]*[]byte{"query": &args.Query, "filter": &args.Filter, "sort": &args.Sort, "page": &args.Page, "result": &args.Result} {
		if *dst, err = jsonColumn(cols[col]); err != nil {
			return nil, fmt.Errorf("search call %s: %w", col, err)
		}
	}
	sc, err := dbgen.New(m.DB).CreateSearchCall(ctx, args)
	if err != nil {
		return nil, fmt.Errorf("create search call: %w", err)
	}
	return &sc, nil
}

// Find returns the search call with the id (ErrRecordNotFound if none).
func (m SearchCallModel) Find(ctx context.Context, id int64) (*SearchCall, error) {
	if m.DB == nil {
		return nil, ErrNoDatabase
	}
	sc, err := dbgen.New(m.DB).GetSearchCall(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRecordNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find search call: %w", err)
	}
	return &sc, nil
}

// List returns search calls in implicit order, optionally limited to those
// whose JSON columns contain like (case-insensitive; a bind parameter), with
// the total count of matching rows.
func (m SearchCallModel) List(ctx context.Context, like string, limit, offset int) ([]SearchCall, int64, error) {
	if m.DB == nil {
		return nil, 0, ErrNoDatabase
	}
	q := dbgen.New(m.DB)
	var lim *int64
	if limit > 0 {
		l := int64(limit)
		lim = &l
	}
	if like == "" {
		rows, err := q.ListSearchCalls(ctx, dbgen.ListSearchCallsParams{Lim: lim, Off: int64(offset)})
		if err != nil {
			return nil, 0, fmt.Errorf("list search calls: %w", err)
		}
		n, err := q.CountSearchCalls(ctx)
		if err != nil {
			return nil, 0, fmt.Errorf("count search calls: %w", err)
		}
		return rows, n, nil
	}
	pattern := "%" + escapeLike(like) + "%"
	rows, err := q.ListSearchCallsMatching(ctx, dbgen.ListSearchCallsMatchingParams{Pattern: pattern, Lim: lim, Off: int64(offset)})
	if err != nil {
		return nil, 0, fmt.Errorf("list search calls: %w", err)
	}
	n, err := q.CountSearchCallsMatching(ctx, pattern)
	if err != nil {
		return nil, 0, fmt.Errorf("count search calls: %w", err)
	}
	return rows, n, nil
}

// escapeLike escapes LIKE wildcards so the term matches literally.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(s)
}
