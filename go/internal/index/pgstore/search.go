package pgstore

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/idsproject/emma/internal/index/schema"
	"github.com/idsproject/emma/internal/index/search"
)

// textConfig is the PostgreSQL text search configuration for the free-text
// fields (title, creator, description, subject, publisher).
const textConfig = "'english'::regconfig"

// sortColumn maps a date sort to its column.
var sortColumn = map[string]string{
	search.SortPublicationDate:     "publication_date",
	search.SortSortDate:            "sort_date",
	search.SortLastRemediationDate: "last_remediation_date",
}

// groupColumn maps a SearchGroup value to its column.
var groupColumn = map[string]string{
	search.GroupTitleID:            "title_id",
	search.GroupRepositoryRecordID: "repository_record_id",
}

// simpleConfig is the fallback text search configuration for a term made
// only of English stop words ("the", "to be or not to be"): the 'english'
// query for it is empty and would match nothing, where the Elasticsearch
// service the Rails application used matched such terms.
const simpleConfig = "'simple'::regconfig"

// simpleSource is the text a tsvector column is built from, for matching a
// stop-word-only term with the 'simple' configuration.
var simpleSource = map[string]string{
	"tsv_all":       "concat_ws(' ', title, creators, subjects, publisher, description)",
	"tsv_title":     "title",
	"tsv_creator":   "creators",
	"tsv_publisher": "publisher",
}

type builder struct {
	args  []any
	where []string
	ranks []string
	// simpleRanks are the rank expressions of stop-word-only terms.
	simpleRanks []string
	// stopOnly marks the terms whose 'english' query is empty.
	stopOnly map[string]bool
}

func (b *builder) arg(v any) string {
	b.args = append(b.args, v)
	return "$" + strconv.Itoa(len(b.args))
}

func (b *builder) cond(format string, v any) {
	b.where = append(b.where, fmt.Sprintf(format, b.arg(v)))
}

func (b *builder) text(column, terms string) {
	if terms == "" {
		return
	}
	if b.stopOnly[terms] {
		tsq := "websearch_to_tsquery(" + simpleConfig + ", " + b.arg(terms) + ")"
		vec := "to_tsvector(" + simpleConfig + ", " + simpleSource[column] + ")"
		b.where = append(b.where, vec+" @@ "+tsq)
		all := "to_tsvector(" + simpleConfig + ", " + simpleSource["tsv_all"] + ")"
		b.simpleRanks = append(b.simpleRanks, "ts_rank("+all+", "+tsq+")")
		return
	}
	tsq := "websearch_to_tsquery(" + textConfig + ", " + b.arg(terms) + ")"
	b.where = append(b.where, column+" @@ "+tsq)
	b.ranks = append(b.ranks, tsq)
}

// identifierTerms normalizes the identifier search terms: typed terms match
// the typed form, bare terms match the bare value.
func identifierTerms(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		p, v := schema.NormalizeIdentifier(id)
		if p != "" {
			out = append(out, p+":"+v)
		} else {
			out = append(out, v)
		}
	}
	return out
}

func (b *builder) filters(q *search.Query) {
	b.text("tsv_all", q.Q)
	b.text("tsv_title", q.Title)
	b.text("tsv_creator", q.Creator)
	b.text("tsv_publisher", q.Publisher)
	if len(q.Identifiers) > 0 {
		b.cond("identifiers && %s::text[]", identifierTerms(q.Identifiers))
	}
	if len(q.Formats) > 0 {
		b.cond("format = ANY(%s::text[])", q.Formats)
	}
	if len(q.FormatFeatures) > 0 {
		b.cond("format_features && %s::text[]", q.FormatFeatures)
	}
	if len(q.A11yFeatures) > 0 {
		b.cond("a11y_features && %s::text[]", q.A11yFeatures)
	}
	if len(q.Collections) > 0 {
		b.cond("collections && %s::text[]", q.Collections)
	}
	if q.FormatVersion != "" {
		b.cond("format_version = %s", q.FormatVersion)
	}
	if q.Repository != "" {
		b.cond("repository = %s", q.Repository)
	}
	if q.LastRemediationDate != "" {
		b.cond("last_remediation_date >= %s::date", q.LastRemediationDate)
	}
	if q.PublicationDate != "" {
		b.cond("publication_date >= %s::date", q.PublicationDate)
	}
	if q.SortDate != "" {
		b.cond("sort_date >= %s::date", q.SortDate)
	}
}

// rank is the relevance expression: the rank of the record's combined text
// against all of the query's full-text terms.
func (b *builder) rank() string {
	var parts []string
	if len(b.ranks) > 0 {
		parts = append(parts, "ts_rank(tsv_all, "+strings.Join(b.ranks, " || ")+")")
	}
	parts = append(parts, b.simpleRanks...)
	if len(parts) == 0 {
		return "0::real"
	}
	return strings.Join(parts, " + ")
}

// order returns the ORDER BY clause for the sort and adds the keyset
// (searchAfterId / searchAfterValue) condition. Title sorts ascend; date
// sorts descend with undated records last; ties are broken by record id.
func (b *builder) order(q *search.Query) string {
	switch q.Sort {
	case "":
		return b.rank() + " DESC, record_id"
	case search.SortTitle:
		if q.SearchAfter {
			v, id := b.arg(strings.ToLower(q.SearchAfterValue)), b.arg(q.SearchAfterID)
			b.where = append(b.where, fmt.Sprintf("(title_sort, record_id) > (%s, %s)", v, id))
		}
		return "title_sort, record_id"
	}
	col := sortColumn[q.Sort]
	if q.SearchAfter {
		id := b.arg(q.SearchAfterID)
		if q.SearchAfterValue == "" {
			b.where = append(b.where, fmt.Sprintf("(%s IS NULL AND record_id > %s)", col, id))
		} else {
			v := b.arg(q.SearchAfterValue)
			b.where = append(b.where, fmt.Sprintf(
				"(%[1]s < %[2]s::date OR (%[1]s = %[2]s::date AND record_id > %[3]s) OR %[1]s IS NULL)", col, v, id))
		}
	}
	return col + " DESC NULLS LAST, record_id"
}

func (b *builder) whereClause() string {
	if len(b.where) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(b.where, " AND ")
}

// Search runs the query.
func (s *Store) Search(ctx context.Context, q *search.Query) ([]schema.Record, error) {
	if s.pool == nil {
		return nil, ErrNoPool
	}
	stop, err := s.stopOnlyTerms(ctx, q.Q, q.Title, q.Creator, q.Publisher)
	if err != nil {
		return nil, fmt.Errorf("search records: %w", err)
	}
	b := &builder{stopOnly: stop}
	b.filters(q)
	var sql string
	if q.Group != "" {
		sql = b.groupSQL(q)
	} else {
		order := b.order(q)
		sql = `SELECT doc FROM "index".records` + b.whereClause() +
			" ORDER BY " + order +
			" LIMIT " + b.arg(q.Size) + " OFFSET " + b.arg(q.From)
	}
	recs, err := s.query(ctx, sql, b.args...)
	if err != nil {
		return nil, fmt.Errorf("search records: %w", err)
	}
	return recs, nil
}

// stopOnlyTerms reports which full-text terms reduce to an empty 'english'
// query (only stop words).
func (s *Store) stopOnlyTerms(ctx context.Context, terms ...string) (map[string]bool, error) {
	var list []string
	for _, t := range terms {
		if t != "" {
			list = append(list, t)
		}
	}
	out := map[string]bool{}
	if len(list) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT t, numnode(websearch_to_tsquery(`+textConfig+`, t)) = 0
		FROM unnest($1::text[]) AS t`, list)
	if err != nil {
		return nil, fmt.Errorf("stop words: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var t string
		var empty bool
		if err := rows.Scan(&t, &empty); err != nil {
			return nil, fmt.Errorf("stop words: %w", err)
		}
		out[t] = empty
	}
	return out, rows.Err()
}

// groupSQL returns the grouped search: a page of at most [search.MaxGroups]
// groups, ordered by their best relevance, with each group's records
// returned contiguously.
func (b *builder) groupSQL(q *search.Query) string {
	key := groupColumn[q.Group]
	size := min(q.Size, search.MaxGroups)
	return `WITH matches AS (
    SELECT doc, record_id, ` + key + ` AS group_key, ` + b.rank() + ` AS rank
    FROM "index".records` + b.whereClause() + `
), groups AS (
    SELECT group_key, max(rank) AS best, min(record_id) AS first
    FROM matches GROUP BY group_key
    ORDER BY best DESC, first
    LIMIT ` + b.arg(size) + ` OFFSET ` + b.arg(q.From) + `
)
SELECT m.doc FROM matches m JOIN groups g USING (group_key)
ORDER BY g.best DESC, g.first, m.rank DESC, m.record_id`
}
