package search

import (
	"context"

	"github.com/idsproject/emma/internal/index/schema"
)

// Backend stores index records and answers searches. The PostgreSQL
// full-text implementation is in package pgstore; an OpenSearch one can be
// added behind the same interface.
type Backend interface {
	// Search returns the records matching q, in result order.
	Search(ctx context.Context, q *Query) ([]schema.Record, error)

	// Upsert inserts or replaces each record (keyed by emma_recordId, i.e.
	// emma_repository, emma_repositoryRecordId, dc_format and
	// emma_formatVersion) in one transaction.
	Upsert(ctx context.Context, records []schema.Record) error

	// Delete removes the identified records and reports, for each
	// identifier, whether anything was removed.
	Delete(ctx context.Context, ids []schema.Identifier) ([]bool, error)

	// Get returns the identified records in request order; identifiers
	// matching nothing are skipped and a record is returned once.
	Get(ctx context.Context, ids []schema.Identifier) ([]schema.Record, error)

	// Ping checks that the backend is reachable.
	Ping(ctx context.Context) error
}
