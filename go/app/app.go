// Package app wires together and runs the EMMA HTTP service: it loads the
// configuration and locale files, opens the database pool, builds the router
// with its middleware, and serves requests with graceful shutdown.
package app

import (
	"context"
	"crypto/rand"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/idsproject/emma/handler"
	"github.com/idsproject/emma/internal/assets"
	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/auth/oidc"
	"github.com/idsproject/emma/internal/auth/ratelimit"
	"github.com/idsproject/emma/internal/authz"
	"github.com/idsproject/emma/internal/config"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/gateway"
	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/mail"
	"github.com/idsproject/emma/internal/metrics"
	"github.com/idsproject/emma/internal/runstate"
	"github.com/idsproject/emma/internal/session"
	"github.com/idsproject/emma/internal/views/account"
	"github.com/idsproject/emma/internal/web"
	"github.com/idsproject/emma/locales"
	"github.com/idsproject/emma/static"
)

// BuildVersion may be set at link time
// (-ldflags "-X github.com/idsproject/emma/app.BuildVersion=...").
var BuildVersion string

// Application holds the shared dependencies of the running service.
type Application struct {
	Logger    *slog.Logger
	Models    data.Models
	Config    *config.Config
	Store     *i18n.Store
	Sessions  *scs.SessionManager
	Assets    *assets.Assets
	Metrics   *metrics.Metrics
	RunState  *runstate.Holder
	Exemption runstate.Exemptions
	Gateway   *gateway.Gateway
	Auth      *handler.AuthDeps
	Wg        sync.WaitGroup
}

// GetLogger returns the application logger.
func (app *Application) GetLogger() *slog.Logger {
	return app.Logger
}

// GetModels returns the data-access models.
func (app *Application) GetModels() data.Models {
	return app.Models
}

// New builds an Application from configuration. pool may be nil (tests);
// then sessions are kept in memory and the database check fails.
func New(logger *slog.Logger, cfg *config.Config, store *i18n.Store, pool *pgxpool.Pool) (*Application, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	assetFS, err := fs.Sub(static.Assets, "assets")
	if err != nil {
		return nil, fmt.Errorf("assets: %w", err)
	}
	publicFS, err := fs.Sub(static.Public, "public")
	if err != nil {
		return nil, fmt.Errorf("public: %w", err)
	}
	catalog, err := assets.New(assetFS, publicFS)
	if err != nil {
		return nil, err
	}
	states, err := runstate.LoadStates(store)
	if err != nil {
		return nil, err
	}
	app := &Application{
		Logger:    logger,
		Models:    data.NewModels(pool),
		Config:    cfg,
		Store:     store,
		Assets:    catalog,
		Metrics:   metrics.New(),
		RunState:  runstate.NewHolder(states, cfg.ServiceUnavailable),
		Exemption: runstate.LoadExemptions(store),
		Gateway:   gateway.New(cfg.GatewaySharedSecret, logger),
	}
	if pool != nil {
		app.Sessions = session.New(stdlib.OpenDBFromPool(pool), session.Options{Secure: !cfg.IsLocal()})
	} else {
		app.Sessions = session.New(nil, session.Options{Secure: !cfg.IsLocal()})
	}
	if cfg.EmmaTestSignIn {
		logger.Warn("EMMA_TEST_SIGN_IN is enabled (DEPLOYMENT=local)")
	}
	app.Auth = app.newAuthDeps(time.Now())
	return app, nil
}

// newAuthDeps builds the Auth slice dependencies: roles, authenticator,
// guards, account views, mailer, OIDC client and rate limiter.
func (app *Application) newAuthDeps(boot time.Time) *handler.AuthDeps {
	cfg, logger := app.Config, app.Logger
	secret := []byte(cfg.Env.EnvString("SECRET_KEY_BASE"))
	if len(secret) == 0 {
		secret = make([]byte, 64)
		_, _ = rand.Read(secret)
		logger.Warn("SECRET_KEY_BASE is not set: using a per-process key (remember-me cookies and reset links end at restart)")
	}
	cost := auth.BcryptCost
	roles := authz.LoadRoles(app.Store)
	app.Models.Users.Hasher = func(pw string) (string, error) { return auth.HashPassword(pw, cost) }
	authn := &auth.Authenticator{
		Users:    app.Models.Users,
		Orgs:     app.Models.Orgs,
		Sessions: app.Sessions,
		Roles:    roles,
		Keys:     auth.NewKeys(secret),
		Logger:   logger,
		Secure:   !cfg.IsLocal(),
		Cost:     cost,
		BootTime: boot,
	}
	redirector := web.Redirector{Sessions: app.Sessions}
	var sender mail.Sender = mail.LogSender{Logger: logger}
	if !cfg.IsLocal() {
		sender = mail.SMTPSender{
			Host: cfg.Env.String("SMTP_DOMAIN"),
			Port: cfg.Env.Int("SMTP_PORT", 25),
			From: cfg.Env.String("MAILER_SENDER"),
		}
	}
	deps := &handler.AuthDeps{
		Auth:          authn,
		Guards:        auth.Guards{Auth: authn, Store: app.Store, Redirector: redirector},
		Roles:         roles,
		Mailer:        sender,
		SignInLimiter: ratelimit.New(signInLimit, signInWindow),
		MailerSender:  cfg.Env.String("MAILER_SENDER"),
		Accounts: &account.Builder{
			Config:      account.LoadConfig(app.Store),
			MinPassword: cfg.Env.Int("MINIMUM_PASSWORD_LENGTH", 0),
			MaxPassword: cfg.Env.Int("MAXIMUM_PASSWORD_LENGTH", 0),
		},
	}
	if cfg.OIDCEnabled {
		deps.OIDC = oidc.New(oidc.Config{
			IssuerURL: cfg.OIDCIssuerURL, ClientID: cfg.OIDCClientID, ClientSecret: cfg.OIDCClientSecret,
		})
	}
	return deps
}

// Sign-in throttling (an addition beyond the Rails application): attempts
// per client IP and per account within a window.
const (
	signInLimit  = 10
	signInWindow = 5 * time.Minute
)

// Run starts the service: it loads configuration, opens the database pool
// and serves HTTP until the process is signalled to stop. It returns the
// first error that prevents startup or clean shutdown.
func Run(ctx context.Context) error {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	store, err := i18n.Load(locales.FS)
	if err != nil {
		logger.Error("Run/i18n/Load", "err", err)
		return err
	}
	cfg, err := config.FromEnvironment(store, BuildVersion)
	if err != nil {
		logger.Error("Run/config/Load", "err", err)
		return err
	}
	if err = cfg.Validate(); err != nil {
		logger.Error("Run/config/Validate", "err", err)
		return err
	}

	dbpool, err := pgxpool.New(ctx, cfg.DBURL)
	if err != nil {
		logger.Error("Run/pgxpool/New", "err", err)
		return fmt.Errorf("open database pool: %w", err)
	}
	defer dbpool.Close()

	app, err := New(logger, cfg, store, dbpool)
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

// RunMigrations applies the database migrations from MIGRATIONS_DIR to
// DB_URL, recording versions in go_schema_migrations.
func RunMigrations() error {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	dir := os.Getenv("MIGRATIONS_DIR")
	if dir == "" {
		dir = config.DefaultMigrationsDir
	}
	start := time.Now()
	from, to, dirty, err := data.RunMigrations(dir, os.Getenv("DB_URL"))
	if err != nil {
		logger.Error("Failed migrations", "err", err)
		return err
	}
	logger.Info("Migrations success", "fromVersion", from, "toVersion", to, "dirty", dirty,
		"table", data.MigrationsTable, "elapsed", time.Since(start))
	return nil
}

// Handler returns the application's root HTTP handler.
func (app *Application) Handler() http.Handler {
	return app.routes()
}
