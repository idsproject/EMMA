// Package jobs holds the River workers that replace the ActiveJob classes of
// app/jobs (good_job backend), and the helpers that enqueue them.
package jobs

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/idsproject/emma/internal/mail"
)

// MailerQueue is the queue of MailerJob (ActionMailer
// deliver_later_queue_name is unset, so ActiveJob's default queue).
const MailerQueue = river.QueueDefault

// MailerMaxAttempts is the attempt limit of MailerJob (ApplicationJob
// `retry_on` with its default of 5 attempts).
const MailerMaxAttempts = 5

// MailerArgs are the arguments of MailerJob: the mailer class and method
// that generated the message (for the job dashboard) and the rendered
// message.
type MailerArgs struct {
	Mailer  string       `json:"mailer"`
	Method  string       `json:"mail_method"`
	Message mail.Message `json:"message"`
}

// Kind implements river.JobArgs.
func (MailerArgs) Kind() string { return "mailer_job" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (MailerArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: MailerQueue, MaxAttempts: MailerMaxAttempts}
}

// MailerWorker is MailerJob (app/jobs/mailer_job.rb), the replacement for
// ActionMailer::MailDeliveryJob: it delivers the message. River records
// the result and errors in river_job (JobResult in the Rails application).
type MailerWorker struct {
	river.WorkerDefaults[MailerArgs]
	Sender mail.Sender
}

// Work implements river.Worker.
func (w *MailerWorker) Work(ctx context.Context, job *river.Job[MailerArgs]) error {
	if err := w.Sender.Send(ctx, job.Args.Message); err != nil {
		return fmt.Errorf("%s.%s: %w", job.Args.Mailer, job.Args.Method, err)
	}
	return nil
}

// Deliverer is ActionMailer's `deliver_later`.
type Deliverer interface {
	DeliverLater(ctx context.Context, mailer, method string, msg mail.Message) error
}

// RiverDeliverer enqueues MailerJob through a River client.
type RiverDeliverer struct {
	Client *river.Client[pgx.Tx]
}

// DeliverLater implements Deliverer.
func (d RiverDeliverer) DeliverLater(ctx context.Context, mailer, method string, msg mail.Message) error {
	if _, err := d.Client.Insert(ctx, MailerArgs{Mailer: mailer, Method: method, Message: msg}, nil); err != nil {
		return fmt.Errorf("enqueue %s.%s: %w", mailer, method, err)
	}
	return nil
}

// DirectDeliverer sends immediately (no job queue: tests without a
// database).
type DirectDeliverer struct {
	Sender mail.Sender
}

// DeliverLater implements Deliverer.
func (d DirectDeliverer) DeliverLater(ctx context.Context, mailer, method string, msg mail.Message) error {
	if err := d.Sender.Send(ctx, msg); err != nil {
		return fmt.Errorf("%s.%s: %w", mailer, method, err)
	}
	return nil
}

// NewClient returns a River client working the MailerJob queue on pool and,
// with bulk, the LookupJob ("normal") and SubmitJob ("submit_normal")
// queues.
func NewClient(pool *pgxpool.Pool, sender mail.Sender, logger *slog.Logger, bulk *BulkDeps) (*river.Client[pgx.Tx], error) {
	workers := river.NewWorkers()
	if err := river.AddWorkerSafely(workers, &MailerWorker{Sender: sender}); err != nil {
		return nil, fmt.Errorf("river workers: %w", err)
	}
	queues := map[string]river.QueueConfig{MailerQueue: {MaxWorkers: 5}}
	if bulk != nil {
		if err := river.AddWorkerSafely(workers, &LookupWorker{Deps: bulk}); err != nil {
			return nil, fmt.Errorf("river workers: %w", err)
		}
		if err := river.AddWorkerSafely(workers, &SubmitWorker{Deps: bulk}); err != nil {
			return nil, fmt.Errorf("river workers: %w", err)
		}
		queues[NormalQueue] = river.QueueConfig{MaxWorkers: 10}
		queues[SubmitQueue] = river.QueueConfig{MaxWorkers: 5}
	}
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Logger:  logger,
		Queues:  queues,
		Workers: workers,
	})
	if err != nil {
		return nil, fmt.Errorf("river client: %w", err)
	}
	if bulk != nil {
		bulk.Client = client
	}
	return client, nil
}
