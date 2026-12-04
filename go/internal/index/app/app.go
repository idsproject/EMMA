// Package app wires together and runs emma-index, the EMMA Unified Index
// service (transformation-definition section 4d): it loads the
// configuration and locale files, opens the database pool, builds the
// router with the gateway middleware and serves the Search and Ingest APIs
// with graceful shutdown.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/gateway"
	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/index/config"
	"github.com/idsproject/emma/internal/index/handler"
	"github.com/idsproject/emma/internal/index/pgstore"
	"github.com/idsproject/emma/internal/index/schema"
	"github.com/idsproject/emma/internal/index/search"
	"github.com/idsproject/emma/locales"
)

// Application holds the shared dependencies of the running service.
type Application struct {
	Logger  *slog.Logger
	Config  *config.Config
	Backend search.Backend
	Enums   *schema.Enums
	Gateway *gateway.Gateway
	Wg      sync.WaitGroup
}

// New builds an Application. It returns the configuration error that must
// prevent startup, if any.
func New(logger *slog.Logger, cfg *config.Config, store *i18n.Store, backend search.Backend) (*Application, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	enums, err := schema.LoadEnums(store)
	if err != nil {
		return nil, err
	}
	return &Application{
		Logger:  logger,
		Config:  cfg,
		Backend: backend,
		Enums:   enums,
		Gateway: gateway.New(cfg.GatewaySharedSecret, logger),
	}, nil
}

// Handler returns the application's root HTTP handler.
func (app *Application) Handler() http.Handler {
	return app.routes()
}

func (app *Application) routes() http.Handler {
	h := &handler.Handler{
		Backend: app.Backend,
		Enums:   app.Enums,
		Logger:  app.Logger,
		APIKey:  app.Config.IngestAPIKey,
	}

	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(gateway.RequestLogger(app.Logger))
	router.Use(app.Gateway.Middleware)
	router.Use(middleware.Recoverer)

	router.Get(gateway.HealthzPath, HandleHealthz)

	// Search API. The Rails SearchService sends no API key.
	// TODO(Q2): confirm which systems call emma-index so the gateway
	// definition (apps-src/emma-index.json, Q1) is keyed where needed.
	router.Get("/search", h.Search)

	// Ingest API, authenticated with X-API-Key (INGEST_API_KEY).
	// TODO(Q3): partner feeds (e.g. Internet Archive metadata) will reach
	// these routes through a keyed gateway definition.
	router.Group(func(r chi.Router) {
		r.Use(h.RequireAPIKey)
		r.Put("/records", h.PutRecords)
		r.Post("/recordDeletes", h.DeleteRecords)
		r.Post("/recordGets", h.GetRecords)
	})

	return router
}

// HandleHealthz answers the container health check (section 4b.2): a plain
// 200 with no authentication and no database or service calls.
func HandleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte("OK"))
}

// Run starts the service: it loads configuration, opens the database pool
// and serves HTTP until the process is signalled to stop.
func Run(ctx context.Context) error {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	cfg, err := config.Load(os.Environ())
	if err != nil {
		logger.Error("Run/config/Load", "err", err)
		return err
	}
	if err = cfg.Validate(); err != nil {
		logger.Error("Run/config/Validate", "err", err)
		return err
	}
	store, err := i18n.Load(locales.FS)
	if err != nil {
		logger.Error("Run/i18n/Load", "err", err)
		return err
	}
	dbpool, err := pgxpool.New(ctx, cfg.DBURL)
	if err != nil {
		logger.Error("Run/pgxpool/New", "err", err)
		return fmt.Errorf("open database pool: %w", err)
	}
	defer dbpool.Close()

	app, err := New(logger, cfg, store, pgstore.New(dbpool))
	if err != nil {
		logger.Error("Run/app/New", "err", err)
		return err
	}
	if err := app.serve(); err != nil {
		logger.Error("Run/app/serve", "err", err)
		return err
	}
	return nil
}

// RunMigrations applies the index migrations from MIGRATIONS_DIR
// (default "index-migrations") to DB_URL. The "index" schema is created if
// missing and search_path is forced to it, so golang-migrate records
// versions in index.go_schema_migrations.
func RunMigrations(ctx context.Context) error {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	cfg, err := config.Load(os.Environ())
	if err != nil {
		logger.Error("Failed migrations", "err", err)
		return err
	}
	dbURL, err := config.MigrationDBURL(cfg.DBURL)
	if err != nil {
		logger.Error("Failed migrations", "err", err)
		return err
	}
	if err := createSchema(ctx, cfg.DBURL); err != nil {
		logger.Error("Failed migrations", "err", err)
		return err
	}
	start := time.Now()
	from, to, dirty, err := data.RunMigrations(cfg.MigrationsDir, dbURL)
	if err != nil {
		logger.Error("Failed migrations", "err", err)
		return err
	}
	logger.Info("Migrations success", "fromVersion", from, "toVersion", to, "dirty", dirty,
		"table", config.Schema+"."+data.MigrationsTable, "elapsed", time.Since(start))
	return nil
}

// createSchema creates the "index" schema; golang-migrate needs it to exist
// before it can create its version table there.
func createSchema(ctx context.Context, dbURL string) error {
	// golang-migrate options ("x-...") are not PostgreSQL parameters.
	u, err := url.Parse(dbURL)
	if err != nil {
		return fmt.Errorf("unable to parse DB_URL: %w", err)
	}
	q := u.Query()
	for k := range q {
		if strings.HasPrefix(k, "x-") {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	conn, err := pgx.Connect(ctx, u.String())
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer conn.Close(ctx) //nolint:errcheck
	if _, err := conn.Exec(ctx, `CREATE SCHEMA IF NOT EXISTS "`+config.Schema+`"`); err != nil {
		return fmt.Errorf("create schema %s: %w", config.Schema, err)
	}
	return nil
}

// serve runs the HTTP server on $SERVERPORT until it receives SIGINT or
// SIGTERM, then shuts down gracefully.
func (app *Application) serve() error {
	srv := &http.Server{
		Addr:              ":" + app.Config.ServerPort,
		Handler:           app.routes(),
		IdleTimeout:       time.Minute,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Minute,
		WriteTimeout:      time.Minute,
	}

	shutdownError := make(chan error)
	go func() {
		quit := make(chan os.Signal, 1)
		signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
		s := <-quit
		app.Logger.Info("caught signal", "signal", s.String())

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			shutdownError <- err
		}
		app.Wg.Wait()
		shutdownError <- nil
	}()

	app.Logger.Info("starting server", "addr", srv.Addr, "deployment", app.Config.Deployment)
	err := srv.ListenAndServe()
	if !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	if err := <-shutdownError; err != nil {
		return err
	}
	app.Logger.Info("stopped server", "addr", srv.Addr)
	return nil
}
