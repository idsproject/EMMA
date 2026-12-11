package app

import (
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"github.com/idsproject/emma/handler"
	"github.com/idsproject/emma/internal/assets"
	"github.com/idsproject/emma/internal/auth"
	"github.com/idsproject/emma/internal/gateway"
	"github.com/idsproject/emma/internal/paths"
	"github.com/idsproject/emma/internal/runstate"
	"github.com/idsproject/emma/internal/views/layout"
	"github.com/idsproject/emma/internal/web"
)

// corsOrigins are the rack-cors origins of config/initializers/cors.rb:
// ActionCable's allowed_request_origins (config/application.rb).
var corsOrigins = []*regexp.Regexp{
	regexp.MustCompile(`^https?://.+-(production|staging)\.private\.(production|staging)(:\d+)?$`),
	regexp.MustCompile(`^https?://.+\.virginia\.edu(:\d+)?$`),
	regexp.MustCompile(`^https?://localhost(:\d+)?$`),
}

func allowedOrigin(origin string) bool {
	for _, re := range corsOrigins {
		if re.MatchString(origin) {
			return true
		}
	}
	return false
}

// corsMiddleware reproduces the two rack-cors rules: any resource for the
// allowed origins, and GET/HEAD/OPTIONS on /search/* for any origin.
func corsMiddleware() func(http.Handler) http.Handler {
	app := cors.Handler(cors.Options{
		AllowOriginFunc:  func(_ *http.Request, origin string) bool { return allowedOrigin(origin) },
		AllowedMethods:   []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"*"},
		AllowCredentials: false,
	})
	search := cors.Handler(cors.Options{
		AllowedOrigins: []string{"*"},
		AllowedMethods: []string{"GET", "HEAD", "OPTIONS"},
		AllowedHeaders: []string{"*"},
	})
	return func(next http.Handler) http.Handler {
		appNext, searchNext := app(next), search(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" && !allowedOrigin(origin) && len(r.URL.Path) > len("/search/") && r.URL.Path[:len("/search/")] == "/search/" {
				searchNext.ServeHTTP(w, r)
				return
			}
			appNext.ServeHTTP(w, r)
		})
	}
}

// publicFiles serves files from public/ and the /assets/ files before
// routing, as ActionDispatch::Static and the asset server do.
func (app *Application) publicFiles(next http.Handler) http.Handler {
	files := map[string]bool{}
	for _, p := range app.Assets.PublicPaths() {
		files[p] = true
	}
	serve := app.Assets.PublicHandler()
	assetFiles := app.Assets.Handler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			if files[r.URL.Path] {
				serve.ServeHTTP(w, r)
				return
			}
			if strings.HasPrefix(r.URL.Path, assets.Prefix) {
				assetFiles.ServeHTTP(w, r)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// layoutBuilder returns the page layout builder.
func (app *Application) layoutBuilder() *layout.Builder {
	return &layout.Builder{
		Store:       app.Store,
		Config:      app.Config,
		Assets:      app.Assets,
		CSRF:        web.CSRF{Sessions: app.Sessions},
		Sessions:    app.Sessions,
		RunState:    app.RunState,
		CurrentUser: viewer,
	}
}

func (app *Application) deps() *handler.Deps {
	redirector := web.Redirector{Sessions: app.Sessions}
	return &handler.Deps{
		Logger:     app.Logger,
		Config:     app.Config,
		Store:      app.Store,
		Models:     app.Models,
		RunState:   app.RunState,
		Layout:     app.layoutBuilder(),
		Metrics:    app.Metrics,
		Redirector: redirector,
		HTTPClient: &http.Client{Timeout: 10 * time.Second},
		AuthDeps:   app.Auth,
		OrgDeps:    app.Orgs,
		Search:     app.Search,
		Uploads:    app.Uploads,
		Manifests:  app.Manifests,
	}
}

// viewer supplies the layout with the signed-in user.
func viewer(r *http.Request) *layout.Viewer {
	id := auth.IdentityOf(r)
	if id == nil {
		return nil
	}
	return &layout.Viewer{Name: id.Account(), Administrator: id.Administrator(), Developer: id.Developer()}
}

func (app *Application) routes() http.Handler {
	deps := app.deps()

	router := chi.NewRouter()
	// Rails has no 405: a path whose route exists only for other methods is
	// an ActionController::RoutingError (404), like any unknown path.
	router.MethodNotAllowed(http.NotFound)
	router.Use(middleware.RequestID)
	router.Use(gateway.RequestLogger(app.Logger))
	router.Use(app.Gateway.Middleware)
	router.Use(middleware.Recoverer)
	router.Use(app.Metrics.Collector)
	// Static files are served before routing (ActionDispatch::Static), and
	// before the format suffix is interpreted.
	router.Use(app.publicFiles)
	// Method override and the format suffix change the method/path that
	// routing sees, so they run on the root router.
	router.Use(web.MethodOverride)
	router.Use(web.Formats)

	router.Get(gateway.HealthzPath, HandleHealthz)

	router.Group(func(r chi.Router) {
		r.Use(corsMiddleware())
		r.Use(web.DefaultCacheControl)
		r.Use(app.Sessions.LoadAndSave)
		r.Use(web.CSRF{Sessions: app.Sessions}.Middleware)
		r.Use(web.FlashMiddleware(app.Sessions))
		r.Use(web.Turbolinks(app.Sessions))
		r.Use(app.Auth.Auth.Middleware)

		// HealthController: includes ParamsConcern and RunStateConcern (but
		// is exempt from run-state redirection); after_action :no_cache on GET.
		healthPage := func(action string) func(http.Handler) http.Handler {
			return chi.Chain(
				web.WithRoute("health", action),
				web.NoCacheOnGet,
				web.DevParams(app.Sessions, app.Config.Deployed),
				web.CurrentPath(app.Sessions),
			).Handler
		}
		handler.NewHealthHandler(deps).Routes(r, healthPage)

		// MetricsController: no callbacks.
		metricsPage := func(action string) func(http.Handler) http.Handler {
			return web.WithRoute("metrics", action)
		}
		(&handler.MetricsHandler{Deps: deps}).Routes(r, metricsPage)

		// ApplicationController#return_to_sender.
		appPage := func(action string) func(http.Handler) http.Handler {
			return web.WithRoute("application", action)
		}
		(&handler.ApplicationHandler{Deps: deps}).Routes(r, appPage)

		// AccountController: UserConcern, ParamsConcern, SessionConcern,
		// RunStateConcern (session_check, cleanup_parameters,
		// set_current_path, session_update).
		accountPage := func(action string) func(http.Handler) http.Handler {
			return chi.Chain(
				web.WithRoute("account", action),
				runstate.CheckAvailability(app.RunState, app.Exemption, deps.Redirector, paths.SystemUnavailable()),
				app.Auth.Auth.SessionCheck,
				web.DevParams(app.Sessions, app.Config.Deployed),
				web.CleanupParameters(deps.Redirector),
				web.CurrentPath(app.Sessions),
				app.Auth.Auth.SessionUpdate,
			).Handler
		}
		(&handler.AccountHandler{Deps: deps}).Routes(r, accountPage)

		// OrgController and EnrollmentController: the same concerns as
		// AccountController (UserConcern, ParamsConcern, SessionConcern,
		// RunStateConcern).
		modelPage := func(ctrl string) func(action string) func(http.Handler) http.Handler {
			return func(action string) func(http.Handler) http.Handler {
				return chi.Chain(
					web.WithRoute(ctrl, action),
					runstate.CheckAvailability(app.RunState, app.Exemption, deps.Redirector, paths.SystemUnavailable()),
					app.Auth.Auth.SessionCheck,
					web.DevParams(app.Sessions, app.Config.Deployed),
					web.CleanupParameters(deps.Redirector),
					web.CurrentPath(app.Sessions),
					app.Auth.Auth.SessionUpdate,
				).Handler
			}
		}
		handler.NewOrgHandler(deps).Routes(r, modelPage("org"))
		// SearchController and SearchCallController: UserConcern,
		// ParamsConcern, SessionConcern, RunStateConcern, PaginationConcern.
		handler.NewSearchHandler(deps).Routes(r, modelPage("search"))
		handler.NewSearchCallHandler(deps).Routes(r, modelPage("search_call"))
		handler.NewEnrollmentHandler(deps).Routes(r, modelPage("enrollment"))
		// UploadController: UserConcern, ParamsConcern, SessionConcern,
		// RunStateConcern, PaginationConcern.
		handler.NewUploadHandler(deps).Routes(r, modelPage("upload"))
		// ManifestController and ManifestItemController: UserConcern,
		// ParamsConcern, SessionConcern, RunStateConcern,
		// PaginationConcern; ToolController#get_job_result only.
		if deps.Manifests != nil {
			handler.NewManifestHandler(deps).Routes(r, modelPage("manifest"))
			handler.NewManifestItemHandler(deps).Routes(r, modelPage("manifest_item"))
			handler.NewManifestHandler(deps).ToolRoutes(r, modelPage("tool"))
			// ActionCable (app/channels): the session identifies the user;
			// the origin must be allowed or the same as the host.
			// TODO(Q1): the Tyk gateway must pass WebSocket upgrades (and
			// long-lived connections) on /cable.
			r.With(web.WithRoute("cable", "connect")).Get("/cable", deps.Manifests.Cable.ServeHTTP)
		}
		// HomeController (slice 8): placeholder welcome and dashboard pages
		// so that redirects to them land on a usable page until then.
		(&handler.HomePlaceholderHandler{Deps: deps}).Routes(r, modelPage("home"))

		// Devise controllers (User::*): RunStateConcern; SessionConcern's
		// session_check and session_update do not apply to Devise controllers.
		devisePage := func(ctrl string) func(action string) func(http.Handler) http.Handler {
			return func(action string) func(http.Handler) http.Handler {
				return chi.Chain(
					web.WithRoute(ctrl, action),
					runstate.CheckAvailability(app.RunState, app.Exemption, deps.Redirector, paths.SystemUnavailable()),
					web.NoCacheOnGet,
				).Handler
			}
		}
		(&handler.UserSessionsHandler{Deps: deps}).Routes(r, devisePage("user_sessions"))
		(&handler.UserPasswordsHandler{Deps: deps}).Routes(r, devisePage("user_passwords"))
		(&handler.UserRegistrationsHandler{Deps: deps}).Routes(r, devisePage("user_registrations"))
		(&handler.UserOmniauthHandler{Deps: deps}).Routes(r, devisePage("user_omniauth_callbacks"))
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
