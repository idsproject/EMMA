# EMMA Rails-to-Go translation progress

Slice order (transformation-definition section 7): 1, 1a, 2, 3, 4, 5, 6, 7, 8.
Only a maintainer changes a status to `done`, after running the pending
checks listed for that slice.

| Slice | Name | Status |
|---|---|---|
| 1 | Foundation | done |
| 1a | EMMA Unified Index | not started |
| 2 | Auth | not started |
| 3 | Orgs and enrollment | not started |
| 4 | Search | not started |
| 5 | Uploads | not started |
| 6 | Manifests and bulk | not started |
| 7 | Downloads and partners | not started |
| 8 | Remaining tools | not started |

---

## Slice 1: Foundation

- **Status:** done
- **Date:** 2026-12-04

### Rails files translated

- `config/env_vars.rb`, `config/boot.rb` (BUILD_VERSION, PRODUCTION_URL,
  STAGING_URL, deployment logic, TRUE/FALSE values),
  `config/locales/env_var.en.yml`, `lib/_configuration.rb`
  (Configuration::EnvVar, config_key/config_page/config_term lookups).
- `config/locales/**` (copied verbatim to `go/locales/`).
- `db/schema.rb` (tables kept per section 2; `orgs.ids_school_id` and
  `orgs.ids_library_id` added; `sessions` uses the scs postgresstore
  schema; good_job tables replaced by River's migrations v0.51.2).
- `config/application.rb` (session key `emma_session`, ActionCable allowed
  origins), `config/initializers/cors.rb`, `config.ru` (Prometheus
  Collector/Exporter), `config/initializers/mime_types.rb`.
- `app/controllers/application_controller.rb` (layout selection,
  `protect_from_forgery with: :reset_session`, `return_to_sender`).
- `app/controllers/health_controller.rb`, `concerns/health_concern.rb`,
  `concerns/run_state_concern.rb`, `concerns/params_concern.rb` (no_cache,
  set_debug, set_dev_controls), `app/models/run_state.rb`.
- `app/controllers/metrics_controller.rb`, `concerns/metrics_concern.rb`.
- `app/views/layouts/application.html.erb`, `modal.html.erb`, `_overlays`,
  `_session`, `_header`, `_banner`, `_nav_bar`, `_flash`, `_footer`,
  `_debug`, `_skip_nav`, `_analytics`, `_copyright`;
  `app/views/health/run_state.{html.erb,json.jbuilder,xml.builder}`.
- Helpers used by the layout: `head_helper/*`, `layout_helper/{main,
  skip_nav,nav_bar,footer,logo,overlay,page_classes,page_language,
  dev_controls}`, `scroll_helper`, `flash_helper`, `session_debug_helper`,
  `sessions_helper` (link markup), `help_helper`/`popup_helper` (banner help
  popup), `lib/matomo.rb` (script element).
- turbolinks gem 5.2.1 redirection, Rack::MethodOverride, Rails CSRF masking,
  Rack nested parameter parsing, ActionDispatch::Static.
- Tests: `test/controllers/health_controller_test.rb`,
  `test/controllers/metrics_controller_test.rb` (assertions translated to
  `go/app/app_test.go`).

### Go packages added

`cmd/emma` (serve, `migrate`), `app` (Application, routes, server),
`handler` (health, metrics, application), `util` (IRIS response envelope),
`internal/config`, `internal/i18n`, `internal/data` (pool, migrations with
`go_schema_migrations`), `internal/gateway` (X-Gateway-Auth, forwarded
headers, request id, keyed caller), `internal/session` (scs +
postgresstore), `internal/web` (formats, method override, CSRF, flash,
Turbolinks, nested params, render helpers, dev params), `internal/runstate`,
`internal/metrics`, `internal/assets`, `internal/paths`,
`internal/views/layout`, `internal/views/health`, `locales`, `static`,
`internal/integrations/` (`.gitkeep` only), `migrations/`,
`docs/selectors/1.md`, `testdata/golden/1/`.

### Edits to earlier slices

None (first slice).

### Decisions and deliberate differences

- The Rails banner's UVA shutdown notice ("The EMMA service will be turned
  off on September 15, 2025") is not reproduced (maintainer decision); the
  Rails non-production notice is shown instead, linking to `PRODUCTION_URL`.
- Footer website link uses `PROJECT_SITE_URL` (section 4f) and is omitted
  while it is unset. TODO: IDS Network sets the URL.
- Search/ingest health checks call `EMMA_INDEX_URL/healthz` (section 4g);
  while unset they report "degraded" with "EMMA_INDEX_URL is not configured".
- `SESSION_ID` in `window.ASSET_OVERRIDES` is a SHA-256 of the session token,
  not the token itself (no JS reads it; keeps the HttpOnly cookie secret).
- Matomo analytics need `ANALYTICS_HOST` set explicitly in the environment,
  so the UVA default host never receives IDS Network traffic.
- `GET /metrics/test` answers `application/json` for every requested format
  (Rails sent `Content-Type: */*` for `Accept: */*`).
- `/metrics` does not list `http_server_exceptions_total` until a panic has
  been counted (client_golang omits empty metric families).
- CORS origins are the Rails ones (UVA hosts and localhost); IDS domains will
  be added when known (see Q1/Q2).
- Static assets are embedded copies of `app/assets/builds`,
  `app/assets/images` and `public/` (`make assets` refreshes them); assets
  are served at `/assets/<name>` and `/assets/<base>-<sha256>.<ext>`.
- No run-state redirect applies yet: of the slice-1 controllers, only
  HealthController includes RunStateConcern and it is exempt.
  `runstate.CheckAvailability` is ready for later slices.
- The layout takes the signed-in user through `layout.Builder.CurrentUser`
  (nil until slice 2).

### Checks passed (run during the transformation)

- `cd go && go build ./... && go vet ./... && go test ./...` with `DB_URL`
  (emma_go_test) and without it.
- Locale tree: the whole `en.emma` tree loaded in Go equals Ruby I18n's tree
  (`testdata/golden/1/locales_emma.json`).
- Golden JSON/XML (recorded from the Rails app on :3999): `/version`,
  `/health/version`, `/health/check/storage`, `/health/check/bogus`,
  `/health/check/database,storage` (with DB), `/health/run_state.json|.xml`,
  `/system_unavailable.json`, `/metrics/test[.json]`; metric HELP/TYPE lines.
- `go run ./cmd/emma migrate` on emma_go_test: version 11 recorded in
  `go_schema_migrations`; migrate up/down test on a scratch schema; every
  fixture table/column of `test/fixtures/*.yml` exists; no unused table or
  `schema_migrations` is created.
- Gateway: 403 without/with wrong secret, `/healthz` always 200, refusal to
  start with DEPLOYMENT≠local and empty secret, keyed routes 403 in local
  mode, X-Forwarded-* ignored in local mode.
- Selectors: every selector in `docs/selectors/1.md` matches the rendered
  page (`app/selectors_test.go`).
- axe-core 4.14.1 (tags wcag2a, wcag2aa, wcag21a, wcag21aa, wcag22aa):
  0 violations on `/health/run_state`, `/system_unavailable` (available and
  SERVICE_UNAVAILABLE=true) and `/health/run_state?modal=true`:
  `npx @axe-core/cli <urls> --tags wcag2a,wcag2aa,wcag21a,wcag21aa,wcag22aa --chromedriver-path ~/.cache/selenium/chromedriver/linux64/158.0.8127.88/chromedriver`
- CVE scan of direct and key transitive dependencies: no known
  vulnerabilities.

### Checks pending

1. **Rails system tests against Go** (HealthTest, MetricsTest): not run,
   because the Rails test runner reloads `db/schema.rb` into the target
   database and would drop the Go tables in emma_go_test. Procedure: add a
   Rails test setting that skips schema maintenance when `APP_HOST` is set,
   then
   `cd go && DB_URL=.../emma_go_test go run ./cmd/emma migrate`,
   start Go with `DEPLOYMENT=local EMMA_TEST_SIGN_IN=true SERVERPORT=8099`,
   and run `APP_HOST=http://localhost:8099 DBNAME=emma_go_test bin/rails test test/system/health_test.rb test/system/metrics_test.rb`.
2. **Keyboard-only pass** (manual): Tab / Shift+Tab / Enter / Space / Escape
   through `/health/run_state` (skip-nav link, banner help popup open/close,
   sign-in link, nav links, dev controls, footer links, scroll-to-top).
3. **axe-core on the signed-in layout**: needs slice 2.

### TODO markers for section 9 questions

- `TODO(Q2)` in `internal/gateway/keyed.go` (which routes get keyed gateway
  definitions).
- Q1 (gateway definitions, websockets) has no code in this slice.

### Slice 1: maintainer validation (2026-12-04, Mark Sullivan)

- Rails system tests against Go (HealthTest, MetricsTest, APP_HOST=http://localhost:8099,
  DBNAME=emma_go_test): passed.
- Keyboard-only pass on /health/run_state: passed.
- axe-core on the signed-in layout: carried forward to slice 2 (needs Auth).

Status changed to `done` by the maintainer.
