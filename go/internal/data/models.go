// Package data is the PostgreSQL data-access layer for the EMMA service.
//
// Each database table is served by a model type holding a pgx connection pool
// and exposing the queries the application needs. [Models] aggregates all of
// those models behind a single value constructed with [NewModels].
//
// The foundation slice owns only the pool, the migrations and the database
// health check; table models are added by the slices that translate the
// corresponding ActiveRecord models.
package data

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Models aggregates every data-access model, giving handlers a single value
// through which to reach the database.
type Models struct {
	DB          *pgxpool.Pool
	Users       UserModel
	Orgs        OrgModel
	Enrollments EnrollmentModel
	SearchCalls SearchCallModel
	Uploads     UploadModel
}

// NewModels returns a [Models] whose every model shares the given connection
// pool.
func NewModels(db *pgxpool.Pool) Models {
	return Models{
		DB:          db,
		Users:       UserModel{DB: db},
		Orgs:        OrgModel{DB: db},
		Enrollments: EnrollmentModel{DB: db},
		SearchCalls: SearchCallModel{DB: db},
		Uploads:     UploadModel{DB: db},
	}
}

// Ping reports whether a pooled database connection is usable.
//
// Translated from HealthConcern#database_status, which checks
// `ActiveRecord::Base.connection_pool.with_connection(&:active?)`.
func (models Models) Ping(ctx context.Context) error {
	if models.DB == nil {
		return ErrNoDatabase
	}
	if err := models.DB.Ping(ctx); err != nil {
		return fmt.Errorf("database ping: %w", err)
	}
	return nil
}
