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
	"net/url"
	"os"
	"sync"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/riverqueue/river"

	"github.com/idsproject/emma/handler"
	"github.com/idsproject/emma/internal/assets"
	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/auth/oidc"
	"github.com/idsproject/emma/internal/auth/ratelimit"
	"github.com/idsproject/emma/internal/authz"
	"github.com/idsproject/emma/internal/cable"
	"github.com/idsproject/emma/internal/config"
	"github.com/idsproject/emma/internal/data"
	"github.com/idsproject/emma/internal/gateway"
	"github.com/idsproject/emma/internal/i18n"
	"github.com/idsproject/emma/internal/jobs"
	"github.com/idsproject/emma/internal/mail"
	"github.com/idsproject/emma/internal/metrics"
	"github.com/idsproject/emma/internal/recaptcha"
	records "github.com/idsproject/emma/internal/records/search"
	"github.com/idsproject/emma/internal/runstate"
	searchsvc "github.com/idsproject/emma/internal/services/search"
	"github.com/idsproject/emma/internal/session"
	"github.com/idsproject/emma/internal/views/account"
	"github.com/idsproject/emma/internal/views/enrollment"
	"github.com/idsproject/emma/internal/views/org"
	searchview "github.com/idsproject/emma/internal/views/search"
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
	Orgs      *handler.OrgDeps
	Search    *handler.SearchDeps
	Uploads   *handler.UploadDeps
	Manifests *handler.ManifestDeps
	// River works the job queues (MailerJob, LookupJob, SubmitJob); nil
	// without a database.
	River *river.Client[pgx.Tx]
	// bulk are the LookupJob / SubmitJob dependencies (completed by
	// newManifestDeps after the River client exists).
	bulk *jobs.BulkDeps
	// cableListener delivers cable broadcasts of other processes.
	cableListener *cable.PGBroadcaster
	Wg            sync.WaitGroup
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
	app.bulk = &jobs.BulkDeps{Logger: logger}
	if app.Orgs, err = app.newOrgDeps(pool); err != nil {
		return nil, err
	}
	app.Search = app.newSearchDeps()
	if app.Uploads, err = app.newUploadDeps(context.Background()); err != nil {
		return nil, err
	}
	app.Manifests = app.newManifestDeps()
	return app, nil
}

// newOrgDeps builds the Orgs and enrollment slice dependencies: the org and
// enrollment page builders, the mailers with the MailerJob queue (River;
// direct delivery without a database), reCAPTCHA and the enrollment rate
// limiter.
func (app *Application) newOrgDeps(pool *pgxpool.Pool) (*handler.OrgDeps, error) {
	cfg := app.Config
	mailer, err := mail.NewMailer(app.Store, !cfg.IsProduction(), cfg.ContactEmail, cfg.EnrollEmail)
	if err != nil {
		return nil, err
	}
	var deliver jobs.Deliverer = jobs.DirectDeliverer{Sender: app.Auth.Mailer}
	if pool != nil {
		client, err := jobs.NewClient(pool, app.Auth.Mailer, app.Logger, app.bulk)
		if err != nil {
			return nil, err
		}
		app.River = client
		deliver = jobs.RiverDeliverer{Client: client}
	}
	captcha := recaptcha.New(cfg.RecaptchaSiteKey, cfg.RecaptchaSecretKey)
	if !captcha.Configured() {
		app.Logger.Warn("reCAPTCHA is not configured: the enrollment form is not verified (DEPLOYMENT=local)")
	}
	return &handler.OrgDeps{
		Orgs:             org.NewBuilder(app.Store),
		Enrollments:      enrollment.NewBuilder(app.Store),
		Mails:            mailer,
		Deliver:          deliver,
		Recaptcha:        captcha,
		EnrollLimiter:    ratelimit.New(signInLimit, signInWindow),
		MailingListEmail: cfg.MailingListEmail,
		MailingListSite:  cfg.MailingListSite,
	}, nil
}

// newSearchDeps builds the Search slice dependencies: the active
// repositories (partner flags), the search page builder and the emma-index
// Search API client.
func (app *Application) newSearchDeps() *handler.SearchDeps {
	cfg := app.Config
	repos := records.LoadRepositories(app.Store, records.PartnerFlags{IA: cfg.IAEnabled, ACE: cfg.ACEEnabled, BV: cfg.BVEnabled})
	lb := app.layoutBuilder()
	b := searchview.NewBuilder(app.Store, lb, app.Assets, repos, cfg.EmmaTestSignIn, !cfg.Deployed)
	if cfg.EmmaIndexURL == "" {
		app.Logger.Warn("EMMA_INDEX_URL is not configured: searches fail")
	}
	// TODO(Q1)/TODO(Q2): emma-index has no public gateway route; EMMA
	// calls it server to server with X-API-Key and X-Gateway-Auth.
	client := searchsvc.New(cfg.EmmaIndexURL, cfg.IngestAPIKey, cfg.GatewaySharedSecret, repos, b.Enums.Values("DublinCoreFormat"))
	host := ""
	if u, err := url.Parse(cfg.ProductionURL); err == nil {
		host = u.Host
	}
	return &handler.SearchDeps{Search: b, Client: client, ProductionHost: host}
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
	// The env_var.en.yml defaults of MAILER_SENDER and SMTP_DOMAIN are UVA's
	// address and relay: only explicitly set values are used; the sender
	// otherwise is CONTACT_EMAIL, and without a relay no mail is sent.
	mailerSender := cfg.Env.EnvString("MAILER_SENDER")
	if mailerSender == "" {
		mailerSender = cfg.ContactEmail
	}
	var sender mail.Sender = mail.LogSender{Logger: logger}
	if !cfg.IsLocal() {
		sender = mail.SMTPSender{
			Host: cfg.Env.EnvString("SMTP_DOMAIN"),
			Port: cfg.Env.Int("SMTP_PORT", 25),
			From: mailerSender,
		}
	}
	deps := &handler.AuthDeps{
		Auth:          authn,
		Guards:        auth.Guards{Auth: authn, Store: app.Store, Redirector: redirector},
		Roles:         roles,
		Mailer:        sender,
		SignInLimiter: ratelimit.New(signInLimit, signInWindow),
		MailerSender:  mailerSender,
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
