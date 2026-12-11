package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/idsproject/emma/internal/data/dbgen"
)

// JobResult is a row of the "job_results" table (app/models/job_result.rb):
// the output, error and diagnostic data of a background job.
type JobResult = dbgen.JobResult

// JobResultColumns is ApplicationJob::Methods::JOB_RESULT_COLUMNS.
var JobResultColumns = []string{"output", "error", "diagnostic"}

// JobResultModel wraps the job_results table.
type JobResultModel struct {
	DB *pgxpool.Pool
}

func (m JobResultModel) q() (*dbgen.Queries, error) {
	if m.DB == nil {
		return nil, ErrNoDatabase
	}
	return dbgen.New(m.DB), nil
}

func rawJSON(v any) ([]byte, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case []byte:
		return x, nil
	case json.RawMessage:
		return x, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("job result: %w", err)
	}
	return b, nil
}

// Create inserts the result record of a job (JobResult.create).
func (m JobResultModel) Create(ctx context.Context, jobID pgtype.UUID) (*JobResult, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	r, err := q.CreateJobResult(ctx, dbgen.CreateJobResultParams{ActiveJobID: jobID, CreatedAt: now, UpdatedAt: now})
	if err != nil {
		return nil, fmt.Errorf("insert job result: %w", err)
	}
	return &r, nil
}

// Update writes the output, error and diagnostic of a result record (nil
// values are stored as NULL).
func (m JobResultModel) Update(ctx context.Context, r *JobResult, output, errv, diag any) error {
	q, err := m.q()
	if err != nil {
		return err
	}
	o, err := rawJSON(output)
	if err != nil {
		return err
	}
	e, err := rawJSON(errv)
	if err != nil {
		return err
	}
	d, err := rawJSON(diag)
	if err != nil {
		return err
	}
	r.Output, r.Error, r.Diagnostic, r.UpdatedAt = o, e, d, time.Now().UTC()
	if err := q.UpdateJobResult(ctx, dbgen.UpdateJobResultParams{ID: r.ID, Output: o, Error: e, Diagnostic: d, UpdatedAt: r.UpdatedAt}); err != nil {
		return fmt.Errorf("update job result: %w", err)
	}
	return nil
}

// Column returns the first stored value of a column for a job
// (JobResult.where(active_job_id:).pluck(column).first); nil if none.
func (m JobResultModel) Column(ctx context.Context, jobID pgtype.UUID, column string) ([]byte, error) {
	q, err := m.q()
	if err != nil {
		return nil, err
	}
	list, err := q.JobResultsFor(ctx, jobID)
	if err != nil {
		return nil, fmt.Errorf("job results: %w", err)
	}
	if len(list) == 0 {
		return nil, ErrRecordNotFound
	}
	r := list[0]
	switch column {
	case "error":
		return r.Error, nil
	case "diagnostic":
		return r.Diagnostic, nil
	}
	return r.Output, nil
}

// FinishBatchWorker records a finished worker job in the batch record
// (output {"batch": [ids], "done": [ids]}) and reports whether it was the
// last one; a worker counted already (a retry) is not counted again.
func (m JobResultModel) FinishBatchWorker(ctx context.Context, batchID pgtype.UUID, worker string) (bool, error) {
	if m.DB == nil {
		return false, ErrNoDatabase
	}
	var last bool
	err := m.DB.QueryRow(ctx, `UPDATE job_results
		SET output = jsonb_set(output, '{done}', (output->'done') || to_jsonb($2::text)), updated_at = now()
		WHERE active_job_id = $1 AND output ? 'batch' AND NOT (output->'done' ? $2::text)
		RETURNING jsonb_array_length(output->'done') >= jsonb_array_length(output->'batch')`, batchID, worker).Scan(&last)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("finish batch worker: %w", err)
	}
	return last, nil
}
