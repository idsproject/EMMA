// Package pgstore is the PostgreSQL full-text [search.Backend] of
// emma-index. Every object lives in the "index" schema, which is always
// named explicitly, so the pool's search_path does not matter.
package pgstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/idsproject/emma/internal/index/schema"
	"github.com/idsproject/emma/internal/index/search"
)

// Store is a [search.Backend] over a pgx pool.
type Store struct {
	pool *pgxpool.Pool
}

var _ search.Backend = (*Store)(nil)

// New returns a Store using pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// ErrNoPool is returned when the store has no database pool.
var ErrNoPool = errors.New("pgstore: no database pool")

// Ping checks that the database is reachable.
func (s *Store) Ping(ctx context.Context) error {
	if s.pool == nil {
		return ErrNoPool
	}
	if err := s.pool.Ping(ctx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}
	return nil
}

const upsertSQL = `
INSERT INTO "index".records (
    record_id, repository, repository_record_id, format, format_version,
    title_id, title, title_sort, creators, publisher, description, subjects,
    identifiers, format_features, a11y_features, collections,
    publication_date, last_remediation_date, sort_date, doc)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16,
    $17::date, $18::date, $19::date, $20)
ON CONFLICT (record_id) DO UPDATE SET
    repository = EXCLUDED.repository,
    repository_record_id = EXCLUDED.repository_record_id,
    format = EXCLUDED.format,
    format_version = EXCLUDED.format_version,
    title_id = EXCLUDED.title_id,
    title = EXCLUDED.title,
    title_sort = EXCLUDED.title_sort,
    creators = EXCLUDED.creators,
    publisher = EXCLUDED.publisher,
    description = EXCLUDED.description,
    subjects = EXCLUDED.subjects,
    identifiers = EXCLUDED.identifiers,
    format_features = EXCLUDED.format_features,
    a11y_features = EXCLUDED.a11y_features,
    collections = EXCLUDED.collections,
    publication_date = EXCLUDED.publication_date,
    last_remediation_date = EXCLUDED.last_remediation_date,
    sort_date = EXCLUDED.sort_date,
    doc = EXCLUDED.doc,
    updated_at = now()`

func nullDate(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// Upsert inserts or replaces every record in one transaction.
func (s *Store) Upsert(ctx context.Context, records []schema.Record) error {
	if s.pool == nil {
		return ErrNoPool
	}
	batch := &pgx.Batch{}
	for i := range records {
		r := &records[i]
		doc, err := json.Marshal(r)
		if err != nil {
			return fmt.Errorf("encode record %s: %w", r.RecordID, err)
		}
		batch.Queue(upsertSQL,
			r.RecordID, r.Repository, r.RepositoryRecordID, r.Format, r.FormatVersion,
			r.TitleID, r.Title, strings.ToLower(r.Title), strings.Join(r.Creator, "; "),
			r.Publisher, r.Description, strings.Join(r.Subject, "; "),
			nonNil(schema.IdentifierTerms(r)), nonNil(r.FormatFeature),
			nonNil(r.AccessibilityFeature), nonNil(r.Collection),
			nullDate(r.PublicationDate), nullDate(schema.LastRemediationDate(r)),
			nullDate(r.SortDate), doc)
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return tx.SendBatch(ctx, batch).Close()
	})
	if err != nil {
		return fmt.Errorf("upsert records: %w", err)
	}
	return nil
}

// idCondition returns the WHERE clause matching one identifier.
func idCondition(id schema.Identifier) (string, []any) {
	if id.Exact() {
		return `record_id = $1`, []any{id.Key()}
	}
	return `repository = $1 AND repository_record_id = $2 AND format = $3`,
		[]any{id.Repository, id.RepositoryRecordID, id.Format}
}

// Delete removes the identified records. An identifier without a format
// version removes every version of the repository/record/format triple.
func (s *Store) Delete(ctx context.Context, ids []schema.Identifier) ([]bool, error) {
	if s.pool == nil {
		return nil, ErrNoPool
	}
	found := make([]bool, len(ids))
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for i, id := range ids {
			where, args := idCondition(id)
			tag, err := tx.Exec(ctx, `DELETE FROM "index".records WHERE `+where, args...)
			if err != nil {
				return err
			}
			found[i] = tag.RowsAffected() > 0
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("delete records: %w", err)
	}
	return found, nil
}

// Get returns the identified records in request order, each once.
func (s *Store) Get(ctx context.Context, ids []schema.Identifier) ([]schema.Record, error) {
	if s.pool == nil {
		return nil, ErrNoPool
	}
	out := []schema.Record{}
	seen := map[string]bool{}
	for _, id := range ids {
		where, args := idCondition(id)
		recs, err := s.query(ctx, `SELECT doc FROM "index".records WHERE `+where+` ORDER BY record_id`, args...)
		if err != nil {
			return nil, fmt.Errorf("get records: %w", err)
		}
		for _, r := range recs {
			if !seen[r.RecordID] {
				seen[r.RecordID] = true
				out = append(out, r)
			}
		}
	}
	return out, nil
}

func (s *Store) query(ctx context.Context, sql string, args ...any) ([]schema.Record, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []schema.Record{}
	for rows.Next() {
		var doc []byte
		if err := rows.Scan(&doc); err != nil {
			return nil, err
		}
		var r schema.Record
		if err := json.Unmarshal(doc, &r); err != nil {
			return nil, fmt.Errorf("decode stored record: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
