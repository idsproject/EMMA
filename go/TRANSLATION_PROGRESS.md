# EMMA Rails-to-Go translation progress

Slice order (transformation-definition section 7): 1, 1a, 2, 3, 4, 5, 6, 7, 8.
Only a maintainer changes a status to `done`, after running the pending
checks listed for that slice.

| Slice | Name | Status |
|---|---|---|
| 1 | Foundation | done |
| 1a | EMMA Unified Index | done |
| 2 | Auth | done |
| 3 | Orgs and enrollment | done |
| 4 | Search | done |
| 5 | Uploads | done |
| 6 | Manifests and bulk | done |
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

### Slice 1: rework (2026-12-08)

Reopened by the maintainer (`built, validation pending`) after the slice 3
zoom pass. Only layout CSS, the layout template and tests changed; the
compiled Rails CSS/JS, the slice 2/3 views and handlers are untouched.

Changes:

- New Go layout stylesheet `internal/views/layout/layout.css`, embedded by
  `internal/views/layout/style.go` and emitted by `layout.templ` `head()` as
  `<style id="layout-css">` right after the `application.css` link (full and
  modal layouts; `layout_templ.go` regenerated). Kept out of `static/assets`
  so `make assets` does not remove it.

Problems and fixes:

- **(a) Tagline overlaps the deployment banner at 200% zoom.** Cause: at
  medium width (420-1290 CSS px) the Rails CSS puts `.notice-area.bottom` at
  `position: absolute; top: 0.5rem; min-width: 100%` over the logo, tagline,
  user name, help and sign-in; it also stuck out 8-12 px (horizontal scroll at
  640 and 960 px). Fix: the notice is in normal flow on its own full-width
  row; the banner and logo area wrap, the tagline and notice text may wrap.
  Also found: wrapped nav bar rows overlapped by the 3px raised border of the
  active link ("Bulk Uploads" / "Account" at 640 px); fixed with a row gap.
- **(b) Floating scroll button covers table cells, inputs and the focused
  element.** Fix: the button has a fixed size (2.75rem; 2.25rem at narrow
  widths, above the 24x24 target minimum) and position, and a right-hand
  gutter as wide as the button offset + size + a small gap is reserved on
  the banner, nav bar, page controls, inline flash, `<main>` and footer
  sections on pages with the button. No content lies under the button at any
  scroll position, so it cannot cover the focused element. The header stays
  non-sticky; popups and the floating flash keep their higher z-index.
  Trade-off: content is about 3.5-4.5rem narrower on the right.
- **(c) 320 CSS px (400% zoom).** Header: no overlap (the tagline stays
  hidden at narrow widths, as in Rails). Horizontal scrolling found and fixed:
  floating flash 100vw wide (includes the scroll bar) now limited to the
  layout width; select2 boxes (inline pixel width) and the model-form grid
  tracks (`1fr` grew to the select2 width) now shrink (`max-width: 100%`,
  `minmax(0, 1fr)`); sign-in page label column (`max-content`, long test
  e-mail addresses) shrinks and long strings wrap; local sign-in / password
  forms stack label above input; truncated select2 placeholders wrap. Wide
  data tables still scroll in their own box.

Problems not fixed: none.

Tests added:

- `testdata/contract/reflow_check.js`: (a) header parts overlap, (b) the
  scroll button covering a link, button, form control, label or table cell
  at top/middle/bottom scroll positions (hit-tested with `elementFromPoint`,
  clipped by scrolling boxes) and covering the focused element on a full Tab
  pass, (c) horizontal page scrolling or content past the right edge outside
  self-scrolling boxes; 44 slice 1, 2 and 3 pages (signed out, test_adm,
  test_man_1, test_dso_1) at 1280x1024 (100%), 960x540 and 640x512 (200%),
  320x256 (400%).
- `app/reflow_test.go`: `TestLayoutStylesheet` (always runs) and
  `TestReflow` (runs the script against a fixture-loaded test server when
  `REFLOW_CHECK=true`, `DB_URL`, `CHROMEDRIVER`, `NODE_PATH` are set).

Checks rerun:

- Reflow check before the fix: 1778 problems on 39 of the 132 page/viewport
  runs at 200%/400%. After: `REFLOW_CHECK=true DB_URL=... go test ./app -run
  TestReflow`: TOTAL 0 on all 176 runs (passed).
- `cd go && go build ./... && go vet ./... && go test ./...` with and without
  `DB_URL`: passed (selector tests for slices 1-3 included).
- axe-core (wcag2a, wcag2aa, wcag21a, wcag21aa, wcag22aa): 0 violations on
  the slice 1 URLs, `axe_slice2.js` (18 pages) and `axe_slice3.js`
  (22 pages).

Pending (maintainer):

1. Keyboard-only pass at 200% and 400% browser zoom in a real browser (not
   headless emulation) on the slice 1-3 pages listed in the slice 3 keyboard
   checklist, including the scroll-to-top button itself.
2. Visual review of the desktop layout with the scroll-button gutter.
3. Rails system tests are unaffected (no selector or markup change except the
   added `<style>`); rerun HealthTest/MetricsTest if desired.

---

## Slice 1a: EMMA Unified Index

- **Status:** done
- **Date:** 2026-12-04

New code written against the existing contract (section 4d), not a
translation: `cmd/emma-index` replaces the UVA/Benetech EMMA Unified Search
and Ingest services so the unmodified Rails app can search, submit, update
and delete records against it.

### Rails files read for the contract (not translated)

- `app/services/search_service/{action/records.rb,common.rb,_properties.rb,error.rb}`
  (GET /search parameters, publisher-only workaround, sort/paging rules,
  error message extraction).
- `app/services/ingest_service/{action/submissions.rb,common.rb,_properties.rb,error.rb}`
  (PUT /records, POST /recordDeletes, POST /recordGets, X-API-Key, 202/207
  handling, `parse_create_errors` message format, 1-based document numbers).
- `app/services/concerns/api_service/{common.rb,error.rb,_properties.rb}`
  (FlatParamsEncoder, JSON bodies, `extract_json` reading `message`).
- `app/records/search/record/{metadata_record.rb,metadata_common_record.rb}`,
  `app/records/search/message/search_record_list.rb`,
  `app/records/ingest/record/{ingestion_record.rb,identifier_record.rb}`,
  `app/records/ingest/message/{response.rb,identifier_record_list.rb}`.
- `app/models/concerns/record/{emma_identification.rb,emma_data.rb,submittable.rb}`,
  `app/models/search_paginator.rb` (searchAfterValue per sort),
  `app/types/{emma_repository.rb,_publication_identifier.rb,oclc.rb,isbn.rb}`.
- `config/locales/type/search.en.yml`, `config/locales/repository.en.yml`
  (enumerations, read at startup from the copied `go/locales/`),
  `config/locales/env_var.en.yml` (`INGEST_API_KEY`, `SERVICE_SEARCH_*`,
  `SERVICE_INGEST_*`), `test/fixtures/uploads.yml` (contract records).

### Go packages added

`cmd/emma-index` (serve, `migrate`), `internal/index/config`,
`internal/index/schema` (MetadataRecord / IdentifierRecord structs,
locale enumerations, ingestion validation, record/title ids),
`internal/index/search` (Query parsing, `Backend` interface),
`internal/index/pgstore` (PostgreSQL full-text backend),
`internal/index/handler` (Search and Ingest API, X-API-Key),
`internal/index/app` (wiring, routes, server, RunMigrations),
`index-migrations/`, `testdata/contract/index_contract.rb`,
`testdata/golden/1a/index_contract.json`, `docs/selectors/1a.md`.

### Edits to earlier slices

- `Makefile`: `build-index`, `migrate-index`, `run-index` targets.
- `README.md`: emma-index section.
- Reused unchanged: `internal/data.RunMigrations` (go_schema_migrations),
  `internal/gateway` (gateway check, request id/logger), `internal/config.ParseDeployment`,
  `internal/i18n`, `locales`, `util` (IRIS envelope).

### Decisions and deliberate differences

- Storage: one `"index".records` table; free-text fields (title, creator,
  description, subject, publisher) use the PostgreSQL `english` text search
  configuration (stemming; maintainer decision) with generated tsvector
  columns and GIN indexes; identifiers, formats, features and collections
  are exact matches (GIN on text[]). `websearch_to_tsquery` gives AND of
  terms and quoted phrases. Queries are hand-written pgx (dynamic search
  SQL does not fit sqlc).
- Computed fields: `emma_recordId` = `repo-rid-fmt[-version]`;
  `emma_titleId` = first standard identifier (ISBN, ISSN, OCLC, LCCN, DOI)
  normalized, else `repo-rid`; `emma_sortDate` (if absent) = first of
  rem_remediationDate, emma_lastRemediationDate, emma_repositoryUpdateDate,
  emma_repositoryMetadataUpdateDate, emma_publicationDate, dcterms_dateAccepted.
  The lastRemediationDate filter/sort uses rem_remediationDate (what
  SearchPaginator sends back), falling back to emma_lastRemediationDate.
- Search: relevance = ts_rank, ties by record id; title ascending; date
  sorts descending, undated last; searchAfterId/searchAfterValue keyset
  paging; from + size <= 10000; size 1..1000 (default 100); date filters
  mean "on or after"; group returns at most 10 groups with each group's
  records contiguous and cannot be combined with sort; publisher-only
  searches and searches with no term or filter answer 400 (IRIS envelope).
  Unknown parameters are ignored; invalid enumeration values answer 400.
- Ingest: required fields emma_repository, emma_repositoryRecordId, dc_title,
  dc_format; enumerations validated against the locale files; unknown
  fields (e.g. the Rails `serializer_type`) are dropped silently; dates are
  normalized to YYYY-MM-DD. 202 with an empty body on success, 207 / 400
  with `{"document-N": [...]}` (1-based) when some / all documents fail.
- Deletion is idempotent (maintainer decision): identifiers matching no
  record count as deleted and "Document not found" is only logged, because
  IngestService raises on any 207 (or 202 with a body) before
  `IGNORED_REMOVE_ERRORS` is applied. An identifier without a format
  version removes every version of the repository/record/format triple.
- Auth: the Ingest API requires `X-API-Key` = `INGEST_API_KEY` (constant
  time; 401 envelope otherwise) and works in local mode without a gateway
  secret. The Search API takes no key (the Rails SearchService sends none).
  emma-index refuses to start without `INGEST_API_KEY`, and outside
  `DEPLOYMENT=local` without `GATEWAY_SHARED_SECRET`. No emma-index route
  reads X-School-Id / X-Library-Id / X-Scope-Level yet.
- Migrations: `emma-index migrate` creates the `index` schema, forces
  `search_path=index` on DB_URL (error if DB_URL names another schema) and
  runs golang-migrate with `x-migrations-table=go_schema_migrations`, so the
  version table is `index.go_schema_migrations`. Default SERVERPORT 8082,
  MIGRATIONS_DIR `index-migrations`.

### Checks passed (run during the transformation)

- `cd go && go build ./... && go vet ./... && go test ./...` with `DB_URL`
  (emma_go_test) and without it (DB tests skip).
- `emma-index migrate` on emma_go_test: `index.go_schema_migrations`
  version 1, not dirty; no `schema_migrations` created; re-run is a no-op
  (also `pgstore.TestMigrate` on a scratch database).
- Index contract (section 8): `testdata/contract/index_contract.rb` run with
  `bin/rails runner` (unmodified Rails app, SERVICE_SEARCH_*/SERVICE_INGEST_*
  pointed at emma-index on :8082) — 21/21 checks passed: put_records of
  Upload-built records (fixture metadata), get_records, keyword / title +
  format / identifier (moved from q) / OCLC leading-zero / publisher-only
  searches, title sort with searchAfter paging, filters + date sort, group,
  400 on a bad parameter, update, 207 partial failure parsed by
  `parse_create_errors`, delete by record and by repository id (all
  formats), empty index at the end.
- Golden files: the 20 recorded Rails requests/emma-index responses
  (`testdata/golden/1a/index_contract.json`) replay byte for byte
  (`pgstore.TestGoldenContract`; no timestamps or generated ids to normalize).
- Exit criteria 14/15 for emma-index: refusal to start without
  GATEWAY_SHARED_SECRET outside local; in local mode the Search and Ingest
  API accept a valid X-API-Key; 403 without X-Gateway-Auth when the secret
  is set (`internal/index/app/app_test.go`).
- No HTML pages: selectors (`docs/selectors/1a.md`) and axe-core have
  nothing to check.

### Checks pending

1. **Rails system tests with Rails pointed at emma-index**
   (`test/system/search_test.rb`, `test/system/uploads_test.rb`): not run.
   They need a seeded index (search_test pages through 3 pages of "man"
   title results and downloads EMMA, BiblioVault, Internet Archive, ACE and
   OpenAlex items) and S3 storage for uploads. Procedure: seed emma-index
   through `PUT /records` with representative partner records, then run
   the Rails app with `SERVICE_SEARCH_TEST`/`SERVICE_INGEST_TEST` (and
   `_STAGING`/`_PRODUCTION`) = `http://localhost:8082`, `INGEST_API_KEY`
   matching emma-index, and `bin/rails test test/system/search_test.rb test/system/uploads_test.rb`
   (partner download tests with partner flags off / stubbed partners).
2. **Index contract through the Rails UI** (search page, upload create /
   edit / delete with a running Rails server against emma-index): the
   service-level contract passed; the browser path is covered by item 1.
3. **Keyboard-only pass**: not applicable (no pages in this slice); a
   maintainer confirms N/A.

### TODO markers for section 9 questions

- `TODO(Q2)` in `internal/index/app/app.go`: which systems call emma-index
  (keyless vs keyed gateway definition for `/search` and the Ingest API).
- `TODO(Q3)` in `internal/index/app/app.go`: partner feeds (Internet
  Archive metadata) reaching the Ingest API through a keyed definition.
- Q1 (apps-src/emma-index.json) has no code in this repository.

Maintainer validation, slice 1a (2026-12-04): build, vet and tests pass
(-count=1); Rails contract script 21/21; recordDeletes answers 202 for
not-found identifiers (definition v0.7, section 4d).

---

## Slice 2: Auth

- **Status:** done
- **Date:** 2026-12-04

### Rails files translated

- Routes: `config/routes.rb` authentication section (`GET /users`,
  `devise_for :users` sessions/passwords/registrations, the devise_scope
  `sign_in_local`, `sign_in_as` and `/users/{new,create,edit_select,edit/:id,update/:id}`
  routes) and every `/account/*` route.
- Controllers: `account_controller.rb`, `user/sessions_controller.rb`,
  `user/passwords_controller.rb`, `user/registrations_controller.rb`,
  `user/omniauth_callbacks_controller.rb` (as OpenID Connect); concerns
  `auth_concern.rb`, `session_concern.rb` (session_check, session_update,
  status messages, auth success/failure redirects, access-denied/fallback
  handlers), `user_concern.rb` (authenticate_user!, check_inactive,
  authentication_failure), `account_concern.rb`, the `model_concern.rb` /
  `response_concern.rb` parts AccountController uses (identifier lists,
  find/new/create/edit/update/delete/destroy records, authorized_* checks,
  invalid_attr, post_response, error_response, failure_status,
  post_redirect), `mail_concern.rb` flags, `params_concern.rb`
  `set_current_path` / `cleanup_parameters`.
- Devise behavior from `config/initializers/devise.rb` (stretches 11,
  case-insensitive stripped email, paranoid, reset within 6 hours,
  remember 2 weeks with expire-on-sign-out, sign-out via DELETE,
  FailureApp redirect/401 bodies, recall on invalid sign-in) and the
  trackable/rememberable/recoverable/database_authenticatable modules.
- Models: `user.rb`, `user/assignable.rb` (status_date), `ability.rb`,
  `ability/role.rb`, `concerns/id_methods.rb#normalize_id_keys`; the Org
  reads they need (`Org#managers`, `Org.instance_for`, `Org.none`).
- Views/decorators: `account/{index,show,new,edit,delete,*_select}`,
  `_details`, `_selected`, `_menu`, `layouts/_menu_page`,
  `account/{index,show,_details}.{json.jbuilder,xml.builder}`,
  `user/sessions/{new,sign_in_local,_local,_synthetic,_omniauth}`,
  `user/passwords/{new,edit,_reset}`, `user/registrations/{new,edit}`,
  `user/_fallback`, `devise/shared/_error_messages`,
  `devise/mailer/reset_password_instructions`, `layouts/mailer`,
  `layouts/_page_controls` (`layout_helper/page_controls.rb`), and the
  AccountDecorator / AccountsDecorator / UserDecorator / BaseDecorator
  parts these render (model_form, details, model table, control icons,
  action_list, select menus, delete form).
- Locales: `cancan.en.yml` (unauthorized messages), `devise.en.yml`,
  `type/ability.en.yml`, `type/account.en.yml`, `record/account.en.yml`,
  page/term sections for account, user, user_sessions, user_passwords,
  user_registrations, user_omniauth_callbacks.
- Tests: `test/controllers/account_controller_test.rb`,
  `test/controllers/user_sessions_controller_test.rb`,
  `test/models/user_test.rb` (assertions in `app/auth_test.go`,
  `internal/data/users_test.go`); fixtures `users.yml`, `orgs.yml`
  (loaded by `internal/testdb`).

### Go packages added

`internal/authz` (roles, ability rules, unauthorized messages),
`internal/auth` (passwords, reset tokens, remember-me cookie, Warden
session user, identity middleware, session_check/session_update, Devise
failure app and guards), `internal/auth/oidc` (OpenID Connect relying
party), `internal/auth/ratelimit`, `internal/mail`,
`internal/data/{users,users_list,orgs}.go` with sqlc queries
(`sqlc.yaml`, `internal/data/queries/*.sql`, generated
`internal/data/dbgen`), `internal/views/account`, `internal/views/user`,
`handler/{account,account_write,auth_support,user_sessions,user_passwords,user_registrations,user_omniauth}.go`,
`app/admin.go` (`emma create-admin`), `internal/testdb` (test-only fixture
loader), `docs/selectors/2.md`, `testdata/golden/2/`,
`testdata/contract/{ability_matrix.rb,axe_slice2.js}`.

### Edits to earlier slices

- `internal/i18n`: `Store.Keys` (locale key order, for role/status menus
  and page lists).
- `internal/web`: lazy flash loading (a request that does not read the
  flash, e.g. a redirect, leaves it for the next request, as Rails does;
  found by the accounts system tests); `CSRFFailed`; `FlashLines`;
  `CurrentPath` / `CleanupParameters` middleware; `XMLBuilder.Raw`,
  `XMLText`.
- `internal/views/layout`: page controls (`layouts/_page_controls`) with
  the skip-nav entry, `Builder.HelpPopup`, `HelpPopupView`, `LinkView`.
- `internal/data/models.go`: `Users`, `Orgs` models.
- `internal/paths`: authentication and account helpers; `Welcome`, `Org`.
- `handler/handler.go`: `Deps` embeds `*AuthDeps`.
- `app/app.go`, `app/routes.go`: auth wiring, identity middleware,
  `layout.Builder.CurrentUser`, account and Devise route groups;
  HealthController pages now also record `app.current_path`.
- `cmd/emma/main.go`: `create-admin` subcommand. `Makefile`: `sqlc`,
  `create-admin`. `README.md`: accounts section.
- `app/selectors_test.go`: quoted attribute values in selectors.
- `internal/config/config_test.go`: production refusal of EMMA_TEST_SIGN_IN.
- `go.mod`: golang.org/x/crypto v0.59.0, github.com/coreos/go-oidc/v3
  v3.22.0, golang.org/x/oauth2 v0.38.0 (go-jose v4.1.8 indirect); CVE scan:
  no known vulnerabilities.

### Decisions and deliberate differences

- Sessions keep the Rails keys (`warden.user.user.key` = `[[id], salt]`,
  `omniauth.auth`, `app.devise.redirect`, `app.devise.failure.message`,
  `app.last_op`, `app.current_path`, `user_return_to`); the session token
  is renewed at sign-in and the session reset at sign-out.
- Passwords: bcrypt cost 11; reset tokens are random, stored as an
  HMAC-SHA256 digest keyed from `SECRET_KEY_BASE`, valid 6 hours; the
  remember-me cookie `remember_user_token` is HMAC-signed, 2 weeks,
  HttpOnly/SameSite=Lax (Secure outside local), and forgotten at sign-out.
  As in Rails (no Devise validatable), password length and confirmation are
  checked in the browser, not on the server; bcrypt's 72-byte limit is
  reported as an error.
- Security hardening beyond Rails: mass assignment is limited to the
  user-editable account fields (Rails allowed every column, including
  `encrypted_password`); the registration update cannot change role or
  organization; `/users/edit/:id` shows another account only when the
  user may edit it; account XML never exposes `encrypted_password` or
  `reset_password_token` (always empty/nil); redirects only go to this
  site; sort parameters never become raw SQL; search terms use bind
  parameters; a sign-in or password reset whose authenticity token fails
  never signs in (login CSRF; Rails reset the session and still signed
  in).
- Additions beyond Rails (requested): failed sign-in / reset attempts are
  rate limited per client IP and per account (10 per 5 minutes; 429 with
  Retry-After; accounts are never locked).
- OIDC (`OIDC_ENABLED=false` by default): routes `GET /users/auth/oidc`
  and `/users/auth/oidc/callback` exist only when enabled; code flow with
  PKCE S256, state and nonce in the session; account = lowercased `eppn`
  matched to `users.email` (never created), blank names filled, provider
  `oidc`; affiliations from the `affiliation` claim or `member@<scope>`;
  missing eppn shows a reworded `shibboleth_failure_html` text kept in
  `handler/user_omniauth.go` (locale files are verbatim). No Shibboleth
  route exists.
- Test sign-in: `/users/sign_in_as` and the "Sign in as" links only with
  `EMMA_TEST_SIGN_IN=true` (refused unless `DEPLOYMENT=local`).
- Email: the password reset email is sent by SMTP (`SMTP_DOMAIN`,
  `SMTP_PORT`, `MAILER_SENDER`) and only logged with `DEPLOYMENT=local`.
  The AccountMailer welcome emails (`welcome=` flags) are computed and
  logged; sending them belongs to slice 3 (mailers).
- Account show: the uploads and manifests sections (`upload/table`,
  `manifest/table`) belong to slices 5/6 and are not rendered yet. The
  dashboard (sign-in landing) and welcome (sign-out landing) pages are
  slice 8 and answer 404 until then.
- The organization cell shows the short name like Rails, but
  `data-raw-value` is the org id (Rails printed a Ruby object inspect).
  The account JSON's nested `org` leaves out `ids_school_id` /
  `ids_library_id`.
- `session_check` signs out only when the server started after the last
  operation (strictly later second); Rails also signed out within the same
  second.
- `app.current_path` is stored uncompressed.
- For JSON/XML, a Record::SubmitError escaping update answers 504 with no
  body and other errors 404 `{"ERROR": ...}` (Rails rescue_from handlers);
  HTML create failures without a `redirect` parameter go back to the
  referrer with the alert.

### Checks passed (run during the transformation)

- `cd go && go build ./... && go vet ./... && go test ./...` with `DB_URL`
  (scratch schemas in emma_go_test, fixtures loaded) and without it.
- Authorization: `Ability#can?` recorded from Rails for every fixture user,
  44 actions and every user/org record (13,468 checks,
  `testdata/golden/2/ability_matrix.json`) equals `authz.Can`.
- Golden JSON/XML recorded from the Rails app (test env, :3999):
  `/account/list_all.{json,xml}` signed out (401) and as test_adm,
  `/account/show_current.{json,xml}`, `/account/list_org.json` as
  test_man_1 — byte-equal after normalizing timestamps, sign-in tracking
  values and host (`TestGoldenAccount`).
- Status codes and redirects of 38 account/session/password requests for
  anonymous, test_adm, test_man_1 and test_dso_1 match the Rails server.
- Controller/model test translations: `TestAccountController`,
  `TestAccountWrites`, `TestUserSessions`, `TestUserValidation`; plus
  local sign-in/trackable/remember-me/rate limit, CSRF reset sign-out,
  password reset, create-admin, OIDC flow against a fake issuer, test
  sign-in and OIDC route gating, no Shibboleth routes.
- Selectors: every selector block of `docs/selectors/2.md` matches the Go
  pages (`TestSelectors2`).
- axe-core 4.x (wcag2a, wcag2aa, wcag21a, wcag21aa, wcag22aa): 0 violations
  on 18 pages: sign-in, sign_in_local, password new/edit, registration
  new/edit, account list_all/list_org/show/show_current/new/edit/
  edit_current/show_select/edit_select/delete_select/delete, signed in as
  administrator, manager and standard user (this also covers the
  signed-in layout carried over from slice 1):
  `NODE_PATH=<npx cache>/node_modules CHROMEDRIVER=<chromedriver> node testdata/contract/axe_slice2.js http://localhost:8098 336732200 220024780`.
- Rails system tests against Go (`APP_HOST=http://localhost:8098
  DBNAME=emma_go_test bin/rails test test/system/accounts_test.rb`):
  17 of 44 pass (index, list_all/list_org for permitted users, show_select
  /edit_select/delete_select anonymous, edit_current/edit/new/delete
  anonymous paths, ...). The failures are listed under pending checks.

### Checks pending

1. **Rails system tests, port-dependent assertions**: with `APP_HOST`
   on a non-80 port, `wait_for_page` / `check_page_select_menu` compare a
   URL without the port with an expected URL that has it (`Browser on page
   "http://localhost/account/edit_current" and not on expected page
   "http://localhost:8098/..."`; 9 tests: show/edit/delete_select for
   member/manager/admin, edit_current x3). Procedure: serve Go on port 80
   (e.g. `sudo setcap cap_net_bind_service=+ep ./emma` and `SERVERPORT=80`)
   and rerun `APP_HOST=http://localhost DBNAME=emma_go_test bin/rails test test/system/accounts_test.rb`.
2. **Rails system tests needing later slices**: tests that sign in from a
   fresh session land on `/home/dashboard` (slice 8), tests that start on
   `/org` (slice 3, new/edit/delete flows), and show/show_current check
   `.uploads-section` / `.manifests-section` (slices 5/6);
   `test/system/user_sessions_test.rb` starts on `/` (slice 8). Rerun both
   files after those slices.
3. **Keyboard-only pass** (manual): Tab / Shift+Tab / Enter / Space /
   Escape through the sign-in page (inline form toggles, remember-me,
   reset form, test sign-in links), sign_in_local, password pages, the
   account list (table, row icons, page controls, skip-nav to page
   controls), select menus (Select2), account form (field-group filter,
   menus, password fields, submit/cancel), delete page, and sign-out.
4. **Campus sign-in with a real issuer**: only exercised against a fake
   issuer; needs CILogon (or SATOSA) client registration (`OIDC_*`).
5. **Password reset email delivery**: SMTP not exercised (local mode logs
   the message); needs IDS SMTP relay settings.

### TODO markers for section 9 questions

- `TODO(Q6)` in `internal/auth/oidc/oidc.go` (CILogon vs SATOSA) and in
  `handler/user_omniauth.go` (campus sign-in failure wording).

Maintainer validation, slice 2 (2026-12-08): build, vet and tests pass;
admin created with create-admin; sign-in checked in the browser.
Carried forward: keyboard-only pass of the slice 2 pages, to be done
together with slice 3. Deferred: Rails system tests needing port 80 or
later slices (rerun after slice 8); real OIDC issuer (Q6); SMTP delivery
(deployment).

---

## Slice 3: Orgs and enrollment

- **Status:** done
- **Date:** 2026-12-08

### Rails files translated

- Routes: `config/routes.rb` organization section (`resources :org, only:
  :index`, `/org/index`, `/org/list_all`, show/show_current/show_select,
  new/create, edit/edit_current/edit_select/update, delete/delete_select/
  destroy, `GET /org/:id` → edit with `id: CURRENT`) and enrollment section
  (`/enrollment`, `/enrollment/index`, show/show_select, new/create,
  edit/edit_select/update, delete/delete_select/destroy, `POST
  /enrollment/finalize`, `GET /enroll` → 301 `/enrollment/new`).
- Controllers: `org_controller.rb`, `enrollment_controller.rb`; concerns
  `org_concern.rb` (current_id?, current_id, current_get/post_params,
  find/new/create/edit/update/delete/destroy_record authorization,
  check_unique, default_fallback_location), `enrollment_concern.rb`
  (create_record with reCAPTCHA and contact check, check_unique against orgs
  and enrollments, finalize_enrollment, new_users_email?),
  `mail_concern.rb` (all generate_* methods, mail_parameter?), the
  ModelConcern / ResponseConcern parts these use (post_redirect,
  post_response, error_response, failure_status, redir_params, expand_ids),
  `UserConcern#authenticate_admin!` / `#role_failure`.
- Models: `org.rb` (instance_for, contacts, user_ids, upload/manifest
  counts, normalize_names!, normalize_long/short_name, before_update
  update_users), `org/assignable.rb` (normalize_attributes, abbreviate_org),
  `org/paginator.rb` (not pageable), `enrollment.rb` (user_list,
  requesting_user, prepare_user_list, complete_enrollment with sequence
  reset and retry), `enrollment/assignable.rb` (normalize_users,
  normalize_notes); Record::Assignable array/textarea splitting.
- Decorators/helpers: `org_decorator.rb`, `orgs_decorator.rb`,
  `enrollment_decorator.rb` (org_users subfields, finalize_button,
  table_org_users_value, EMPTY_VALUE), `enrollments_decorator.rb`,
  `enrollment_helper.rb` (production_enroll_link), `recaptcha_helper.rb`,
  and the BaseDecorator / BaseCollectionDecorator parts (render_table,
  details, list_row, model_form, form_hidden, status_marker, items_menu,
  action_list, delete_form, page controls).
- Views: `app/views/org/**` and `app/views/enrollment/**` (HTML, JSON,
  XML), `app/views/account_mailer/**`, `app/views/enrollment_mailer/**`,
  `layouts/mailer.{html,text}.erb`.
- Mailers/jobs: `application_mailer.rb` (email_elements,
  interpolate_message!, format_body, wrap_lines, as_text, join_addresses),
  `account_mailer.rb`, `enrollment_mailer.rb`, `app/jobs/mailer_job.rb`.
- Locales (read, verbatim): `record/org.en.yml`, `record/enrollment.en.yml`,
  `page.en.yml` org/enrollment sections, `term.en.yml` org/enrollment,
  `mail.en.yml`, `project.en.yml`, `type/account.en.yml` (MemberStatus).
- Tests: `test/controllers/org_controller_test.rb`,
  `test/controllers/enrollment_controller_test.rb`,
  `test/models/org_test.rb`, `test/models/enrollment_test.rb`, the mailer
  previews (assertions in `app/org_test.go`, `internal/data/orgs_test.go`,
  `internal/mail/mail_test.go`); fixtures `orgs.yml`, `enrollments.yml`.

### Go packages added

`handler/{org,enrollment,model_support}.go`, `internal/views/model`
(generic model pages: table, details, form, menus, delete page, page
controls, action links), `internal/views/org`, `internal/views/enrollment`,
`internal/views/content` (embedded mail templates, section 4f),
`internal/mail/mailer.go` (ApplicationMailer, AccountMailer,
EnrollmentMailer), `internal/jobs` (MailerJob River worker, deliverers),
`internal/recaptcha`, `internal/data/{orgs,enrollments}.go` with sqlc
queries `internal/data/queries/{orgs,enrollments}.sql`,
`docs/selectors/3.md`, `testdata/golden/3/`,
`testdata/contract/axe_slice3.js`.

### Edits to earlier slices

- `handler/account_write.go`: `welcomeEmails` now sends the AccountMailer
  messages through MailConcern (slice 2 only logged them).
- `handler/handler.go`: `Deps` embeds `*OrgDeps`.
- `internal/auth/guards.go`: `Guards.AuthenticateAdmin`
  (authenticate_admin! / role_failure).
- `internal/mail/mail.go`: `Message` gains From, CC, BCC, Reply-To and a
  text part (multipart/alternative); `Encode`; header-injection checks for
  every header.
- `internal/config`: `CONTACT_EMAIL`, `ENROLL_EMAIL`, `RECAPTCHA_*`
  settings and the two new start-up refusals; `config_test.go` and
  `app/gateway_test.go` give production-mode tests these settings.
- `internal/data/models.go` (`Enrollments`), `internal/data/orgs.go`
  (write queries and helpers; `queries/orgs.sql` replaced the read-only
  file), `sqlc.yaml` (enrollments.ip_domain override), regenerated
  `internal/data/dbgen`.
- `internal/testdb`: loads `enrollments.yml` in file order.
- `internal/views/layout`: `Options.Scripts` / `Head.Scripts` (async
  external scripts in `<head>`, used for the reCAPTCHA API script).
- `internal/views/account/account.templ`: an empty account table has an
  empty `<tbody>` as in Rails (the "NONE FOUND" row broke
  `check_item_table` on org pages without users).
- `internal/web/format.go`: `ExplicitFormat` (redirects keep a `.json` /
  `.xml` suffix only when the request gave one, as `params[:format]`).
- `internal/paths`: org and enrollment helpers.
- `app/app.go`, `app/routes.go`, `app/server.go`: OrgDeps wiring, River
  client started with the server and stopped at shutdown, org/enrollment
  route groups.
- `go.mod`: github.com/riverqueue/river v0.51.2 and
  riverdriver/riverpgxv5 v0.51.2 (same version as the River migrations
  copied in slice 1) with riverdriver, rivershared, rivertype v0.51.2 and
  tidwall gjson v1.20.0 / sjson v1.2.5 / match v1.2.0 / pretty v1.2.1;
  CVE scan: no known vulnerabilities.
- `app/routes.go` (post-validation fix): `router.MethodNotAllowed(http.NotFound)`.
  Rails has no 405; a path routed only for other methods is a RoutingError
  (404). This applies to every EMMA route, e.g. a raw `POST
  /account/update/:id` is now 404 instead of chi's 405. emma-index keeps
  its own router and is unchanged.
- `go/.gitignore` (new): ignores the built binaries `/emma`, `/emma-index`
  and `*.test`; the `go/emma` binary committed by mistake is removed from
  the index (`git rm --cached`).

### Decisions and deliberate differences

- IDS member mapping (section 4b.7): `ids_school_id` / `ids_library_id`
  are shown on the org form and details for administrators only and only
  administrators can set them; labels are defined in Go
  (`internal/views/org`) because the locale files stay verbatim. They are
  left out of the org JSON/XML (byte parity with Rails).
- Contact addresses: `CONTACT_EMAIL` (also HELP_EMAIL) and `ENROLL_EMAIL`
  replace `en.emma.contact.email` / `en.emma.enroll.email` wherever pages
  and emails use them. `DEPLOYMENT=local` defaults to
  `emma-contact@example.org` / `emma-enroll@example.org`; staging and
  production refuse to start without them. The mailing list address/site
  still come from `project.en.yml` (UVA values; to be replaced when IDS
  Network has a list).
- reCAPTCHA (v2 invisible, as Rails): active for non-administrators when
  `RECAPTCHA_SITE_KEY` and `RECAPTCHA_SECRET_KEY` are set; staging and
  production refuse to start without them; a local instance without keys
  runs unverified (logged at start-up). Verification posts to the
  recaptcha.net siteverify endpoint with a 3 s timeout.
- Enrollment requests are rate limited per client IP (10 per 5 minutes,
  the sign-in limits; 429 with Retry-After); administrators are exempt.
- Mail: messages are rendered when queued and delivered by the River
  MailerJob worker (queue `default`, 5 attempts); River keeps the result in
  `river_job` (the Rails JobResult record is not written). Local instances
  only log messages. Only administrators may override `to`, `from`, `cc`,
  `bcc` and `subject` through URL/form parameters (Rails let anyone,
  including the anonymous enrollment form, set them). The enrollment
  ticket is sent from ENROLL_EMAIL with the requester as Reply-To (Rails
  used the requester's address as From).
- Mail content (section 4f): the new-organization / new-manager welcome
  body, which Rails fetched from emma.uvacreate.virginia.edu, is a local
  placeholder (`internal/views/content/mail/new_org.html`, TODO for IDS
  Network wording); the new-user and enrollment-request bodies translate
  the Rails partials (the new-user text still names UVA; TODO for IDS
  wording). Text parts match Rails byte for byte.
- Mass assignment is limited to the user-editable fields
  (`data.OrgAssignableFields`, `data.EnrollmentAssignableFields`);
  `admin_notes` only from administrators.
- The org contact menu lists every account for administrators and only
  the organization's own accounts for managers (Rails listed every account
  to managers).
- Rails bugs not reproduced: `Org.normalize_names!` called the instance
  method `abbreviate_org` on the class, so creating an org or enrollment
  without an abbreviation raised; Go derives the abbreviation. Rails answered
  a manager asking for a nonexistent org with another org's name in the
  message.
- "Not found" messages use `emma.term._common.not_found` ("Record N not
  found"); Rails picked the upload term ("Entry N not found").
- Status markers interpolate the field label into the tooltip ("'Full
  Name' is a required field"); Rails showed the raw "%{this}" placeholder.
  Subfield labels of org_users carry no `data-field` / `data-required`
  (model-form.js set `aria-required` on them, an axe violation); the name
  attribute Rails put on those labels is dropped.
- Org show pages do not have the uploads and manifests sections yet
  (slices 5 and 6); their selectors are listed under "Deferred to later
  slices" in `docs/selectors/3.md`, not as slice 3 fixed selectors.
- `/org/update/:id` and `/enrollment/update/:id` accept PUT and PATCH only
  (Rails `VIA_UPDATE`); a raw POST without `_method` is 404
  (`TestUpdateRoutesNoRawPost`). Create routes keep PUT/PATCH/POST
  (`VIA_CREATE`).
- Empty model tables have an empty tbody (as Rails).

### Checks passed (run during the transformation)

- `cd go && go build ./... && go vet ./... && go test ./...` with `DB_URL`
  (scratch schemas, fixtures loaded) and without it.
- Status codes and redirects: 396 GET requests (anonymous, test_adm,
  test_man_1, test_dso_1; HTML and JSON Accept) recorded from the Rails
  app (`testdata/golden/3/status_matrix.json`) are replayed by
  `TestStatusMatrix3`; all match except one deliberate difference
  (manager, nonexistent org). Write actions (org create/update/destroy,
  enrollment create/update/destroy/finalize, error paths) compared
  against Rails by hand: same statuses, redirects and flash messages.
- Golden JSON/XML recorded from Rails (`/org/list_all`, `/org/show/:id`,
  `/org/show_current`, `/enrollment`, `/enrollment/show/:id`, 401 for
  anonymous) byte-equal after normalizing timestamps, host and the
  upload/manifest counts (`TestGoldenOrgEnrollment`).
- Mailer text parts byte-equal to the Rails messages
  (`internal/mail/mail_test.go`, `testdata/golden/3/mail_*.txt`).
- Element signatures (tag, id, classes, data-*, names) of the org and
  enrollment pages compared with the Rails pages: equal except the
  deliberate differences above.
- Selectors: every block of `docs/selectors/3.md` matches the Go pages
  (`TestSelectors3`).
- axe-core 4.x (wcag2a, wcag2aa, wcag21a, wcag21aa, wcag22aa): 0 violations
  on 22 pages (anonymous enrollment form; admin org list/show/menus/new/
  edit/delete and enrollment index/show/menus/new/edit/delete; manager org
  show_current/edit_current/show_select; member org show_current and
  enrollment form):
  `NODE_PATH=<npx cache>/node_modules CHROMEDRIVER=<chromedriver> node testdata/contract/axe_slice3.js http://localhost:8098 980190962 336732200 220024780`.
- Rails system tests against Go (`APP_HOST=http://localhost:8098
  DBNAME=emma_go_test bin/rails test test/system/orgs_test.rb
  test/system/enrollments_test.rb`): orgs 15/41, enrollments 11/28 pass;
  every failure is one of the pending causes below.

### Checks pending

1. **Rails system tests, port-dependent assertions** (select-menu action
   and current-URL comparisons against `http://localhost:8098`): rerun with
   Go on port 80: `sudo setcap cap_net_bind_service=+ep /tmp/emma-go`,
   `SERVERPORT=80`, then
   `APP_HOST=http://localhost DBNAME=emma_go_test bin/rails test test/system/orgs_test.rb test/system/enrollments_test.rb`.
2. **Rails system tests needing later slices**: every test that signs in
   from a fresh session lands on `/home/dashboard` (slice 8) and expects
   its "Signed in" flash; the enrollment `new` tests end on `/home/welcome`
   (slice 8); org `show` / `show_current` check `.uploads-section` and
   `.manifests-section` (slices 5 and 6). Rerun both files after those
   slices.
3. **Keyboard-only pass** (manual; combined checklist for the slice 2
   pages carried forward and the slice 3 pages), Tab / Shift+Tab / Enter /
   Space / Escape on a Go server started with
   `DEPLOYMENT=local EMMA_TEST_SIGN_IN=true SERVERPORT=8098`:
   - signed out: `/users/sign_in` (inline form toggles, remember-me, reset
     form, test sign-in links), `/users/sign_in_local`,
     `/users/password/new`, `/enrollment/new` (all fields, org_users
     subfields, comments, Send/Cancel, production-enroll link);
   - as test_adm: `/account/list_all`, `/account/show_current`,
     `/account/new`, `/account/edit/336732200`, `/account/show_select`
     (Select2 menu), `/account/delete/220024780`, `/org/list_all` (table,
     sort toggles, row icons, page controls, skip-nav), `/org/show/980190962`
     (details, users table), `/org/show_select`, `/org/new` (field-group
     filter, Contact and Status menus, IDS fields), `/org/edit/336732200`,
     `/org/delete/220024780` (More toggle, Delete, Cancel), `/enrollment`,
     `/enrollment/show/980190962` (Create New Organization button),
     `/enrollment/edit/980190962`, `/enrollment/delete/220024780`;
   - as test_man_1: `/account/list_org`, `/org/show_current`,
     `/org/edit_current`;
   - as test_dso_1: `/account/edit_current`, `/users/edit`, sign-out.
4. **reCAPTCHA with real keys**: only exercised against a stub siteverify
   service; needs IDS Network site/secret keys (`RECAPTCHA_SITE_KEY`,
   `RECAPTCHA_SECRET_KEY`) and a browser pass of the enrollment form.
5. **SMTP delivery** of the AccountMailer / EnrollmentMailer messages:
   not exercised (local mode logs them); needs the IDS SMTP relay
   (`SMTP_DOMAIN`, `SMTP_PORT`) and real `CONTACT_EMAIL` / `ENROLL_EMAIL`.
6. **IDS Network wording** for the welcome emails
   (`internal/views/content/mail/new_org.html`, `new_user.html`).

### TODO markers for section 9 questions

- `TODO(Q2)` in `internal/views/org/org.go` (keyed gateway routes that
  will authorize against `orgs.ids_school_id` / `ids_library_id`).
- Q6 (campus sign-in) is unchanged; the org `ip_domain` field still
  describes Shibboleth hosts (locale text kept verbatim).

Maintainer validation, slice 3 (2026-12-08): build, vet and tests pass;
combined keyboard-only pass of slice 2 and slice 3 pages done. 200% zoom:
forms reflow, header scrolls away, wide tables scroll horizontally; two
layout defects found (header tagline overlaps the deployment banner; the
floating scroll-down button covers content), moved to a slice 1 rework.
Merged as a squash commit so the stray go/emma binary stays out of the
history. Deferred: real reCAPTCHA keys, SMTP, IDS contact addresses and
wording (deployment); Rails system tests needing port 80 or slices 5, 6, 8.

Maintainer validation, slice 1 rework (2026-12-08): header tagline no
longer overlaps the banner at 200%; the scroll button has its own strip
and does not cover content or focus; no page-level horizontal scrolling
at 400%; reflow check (REFLOW_CHECK=true) reports 0 problems on 44 pages.
Slice 1 set back to done. Rails system tests remain in the full rerun
after slice 8.

---

## Slice 4: Search

- **Status:** done
- **Date:** 2026-12-09

### Rails files translated

- Routes: `config/routes.rb` search section (`GET /search/advanced`,
  `/search/api` and `/search/direct` → direct, `/search/validate`,
  `resources :search, only: %i[index show]`) and `resources :search_call,
  only: %i[index show]`. `/search/image` is not routed (deliberate, below).
- Controllers: `search_controller.rb` (index, show, advanced, direct,
  validate and the before_action chain identifier_alias_redirect,
  invalid_identifier_redirect, identifier_keyword_redirect,
  set_immediate_search, set_search_engine, set_search_results,
  set_search_style), `search_call_controller.rb`; concerns
  `search_concern.rb` (index_search, save_search, index/show values,
  set_search_feature), `search_call_concern.rb`, `engine_concern.rb`
  (one engine), `pagination_concern.rb` (cleanup_pagination),
  SerializationConcern index/show values for these controllers.
- Services: `search_service.rb`, `search_service/{common,definition,
  error,properties,status,action/records}.rb` and the ApiService parts they
  use (get_parameters, aliases, encode/quote, error classes and messages).
- Records: `app/records/search/**` (MetadataRecord, SearchRecordList,
  SearchTitleList / TitleRecord hierarchy), `app/models/search_call.rb`,
  `search_result.rb` (read; no Go model, see below), PublicationIdentifier
  (`lib/emma/...` / `app/models/publication_identifier/**`: Isbn, Issn,
  Doi, Oclc, Lccn, Upc), `search_term.rb`, `paginator.rb` /
  `search_paginator.rb`.
- Decorators/helpers: `search_decorator.rb`, `searches_decorator.rb`,
  `search_title_decorator.rb`, `search_record_decorator.rb`,
  `search_call_decorator.rb`, `search_calls_decorator.rb`, BaseDecorator
  `list`, `fields`, `hierarchy`, `retrieval`, `pagination`;
  `search_terms_helper.rb`, `search_modes_helper.rb`,
  `layout_helper/{search_bar,search_filters}.rb`, `repository_helper.rb`,
  `logo_helper.rb`, `tree_helper.rb`, `layout_helper/dev_controls.rb`
  (search debug toggle).
- Views: `app/views/search/{index,advanced,show,_*}.html.erb`, JSON/XML
  builders, `app/views/search_call/{index,show,_details}`,
  `layouts/_search*.html.erb`.
- Locales (read, verbatim): `record/search.en.yml`,
  `record/search_call.en.yml`, `type/search.en.yml`, `page.en.yml` search
  and search_call sections, `term.en.yml` search/list/hierarchy/repository,
  `repository.en.yml`.
- Tests: `test/controllers/search_controller_test.rb`,
  `test/controllers/search_call_controller_test.rb`,
  `test/models/search_call_test.rb` (assertions in `app/search_test.go`);
  fixtures `search_calls.yml`; system tests `search_test.rb`,
  `search_calls_test.rb`.

### Go packages added

`internal/records/pubid` (PublicationIdentifier), `internal/records/search`
(MetadataRecord schema, repositories and partner flags, normalization,
TitleRecord, field hierarchy, JSON/XML serialization),
`internal/services/transport` (shared client: timeout, X-Request-Id,
GET retries), `internal/services/search` (Search API client),
`internal/views/htmlx` (escaping HTML fragment builder),
`internal/views/search` (fields, enumerations, ISO 639 table, result
lists, title hierarchy, retrieval and record links, pagination, header
search bar and filters, pages), `internal/views/searchcall`,
`internal/web/ordered.go` (ordered parameters, make_path),
`internal/data/search_calls.go` with `queries/search_calls.sql` (sqlc),
`handler/search.go`, `handler/search_call.go`, `docs/selectors/4.md`,
`testdata/golden/4/` (pubid, records, search_fields, index_seed,
index_requests.tsv, status_matrix.tsv), `testdata/contract/{make_index_seed.rb,
seed_index.sh,pubid_record.rb,axe_slice4.js}`.

### Edits to earlier slices

- `app/app.go`, `app/routes.go`: Search deps (`newSearchDeps`), routes for
  SearchController and SearchCallController, `layoutBuilder()`.
- `handler/handler.go`: `Deps.Search`.
- `internal/config`: `IngestAPIKey` (`INGEST_API_KEY`) and
  `SearchSaveSearches` (`SEARCH_SAVE_SEARCHES`, default false in Go).
- `internal/data/models.go`: `SearchCalls`; `internal/testdb` loads
  `search_calls.yml` (JSON columns in fixture key order).
- `internal/paths`: search and search_call helpers.
- `internal/views/layout`: `Options.Search` (header search section),
  `Options.SkipNav` (skip-nav entry for the search form),
  `Options.BodyClasses` (`title_results` / `file_results`); the
  "Search debug" dev control (ParamsConcern::SPECIAL_DEBUG_CONTROLLERS);
  `layout.css` rules for the search pages (24px targets for the search
  bar clear/add/remove controls, result grid and dev controls at narrow
  widths, the scroll-button gutter for the header search section, long
  values that grow instead of scrolling at 400%).
- `internal/i18n/yaml.go`: key order with several `<<` merges follows the
  final value of each key (Hash#merge!); the search types were listed with
  `q` first instead of last.
- `internal/index/pgstore/search.go` (slice 1a defect exposed by slice 4,
  maintainer decision): a term made only of English stop words ("the",
  "It", "To be or not to be") is matched with the `simple` text search
  configuration; every other term keeps `english`. The Rails download
  system tests search `title=the`, which matched nothing before.
- `app/selectors_test.go`: `[attr*=value]` selectors.

### Decisions and deliberate differences

- **One engine**: emma-index (`EMMA_INDEX_URL`) is the only search engine.
  The `engine` parameter is removed with a redirect, as in Rails, but never
  selects another host; the session engine key is cleared.
- **Partner records**: records of repositories whose flag is off
  (`IA_ENABLED`, `ACE_ENABLED`, `BV_ENABLED`) are dropped after the index
  call; the next-page link uses the unfiltered record count, so paging is
  unchanged. Their filter menu entries are hidden.
- **`/search/image`** is not routed (no Go code for the image search).
- **Title-mode JSON**: Rails dumps Ruby internals for each record
  (`serializer_type`, `exception`, `serializer`, `field_definitions`,
  `field_names`); Go writes each record as `/search/direct.json` does
  (fields sorted). No client code reads those keys.
- **SearchCall** (maintainer decision): `SEARCH_SAVE_SEARCHES` defaults to
  false in Go, so no `search_calls` rows are written and the search_call
  pages list only existing rows. When true, each search is stored with the
  intended `SearchCall::PARAMETER_MAP` mapping (query terms under `query`,
  filters under `filter`, `sort.order`, `page.number`/`limit`,
  `result.total`) and the user id; Rails' `map_parameters` wrote nearly
  empty rows. `as_search_parameters` (show JSON/XML) reads the stored
  string keys. **Before enabling it**, IDS Network must decide on enabling,
  a retention period, and whether to keep the link to the user: the rows
  hold search terms linked to the account that searched.
- **search_call list JSON/XML**: Rails answers 404 (`String does not have
  #dig method`); Go answers `{"search_calls":{"properties":{"total":N},
  "list":[...]}}`. The `like` parameter is a case-insensitive substring
  match on the JSON columns (bind parameter); `expand` (raw SQL extended
  table) is not supported.
- **Search errors**: the HTML page shows the error in the flash (Rails
  rendered an empty flash container); the XML error body is the message
  (Rails wrote `#<ExecReport:0x...>`). JSON keeps the ExecReport shape.
  A failed direct search page answers 204 with no body, as Rails does.
- **Spurious self-redirect not reproduced**: Rails'
  `cleanup_pagination` calls `will_redirect` after `conditional_redirect`
  has run, so the flag stays in the session and the next request of a
  signed-in session is redirected to itself. Go does not do this.
- **Missing-template bodies** (`/search.json` without terms, 400;
  `/search/advanced.json`, 404) omit Rails' "Searched in" view paths.
- **Markup** (section 4a): `role="search"` landmark and the search bar
  group have an accessible name; invalid `disabled`/`default` attributes on
  the page-size label are dropped; table caption and `scope="col"` on the
  search_call table (as the slice 3 tables); help popups follow the slice 1
  markup. JavaScript hooks are kept (`docs/selectors/4.md`), including the
  plain `path` attribute on the retrieval probe the system test uses.
- **Dev controls**: the "Suppress"/"Debug"/"Search debug" links keep the
  slice 1 parameter handling (the page `limit` is not carried, and
  `/search/direct` links stay on `/search/direct`).

### Checks passed (run during the transformation)

- Build: `cd go && go build ./... && go vet ./... && go test ./...`
  (DB_URL set; PostgreSQL 16).
- Rails parity, reference app on :3999 against the seeded emma-index
  (338 records, `testdata/golden/4/index_seed.json`): normalized outlines
  of `#main` are identical for `/search?title=man` (pages 1 to 3, with
  filters, sort and limit), `/search/direct?title=man` (pages, limit,
  signed out, test_dso_1, test_staff_1), `/search/advanced`, `/search`,
  `/search_call/392175493` (except the fixture load timestamp); the header search bar and filters differ only
  by the deliberate accessible names and dropped label attributes.
- JSON/XML: `/search.json`, `/search.xml`, `/search/direct.json|.xml`,
  `/search/:id.json|.xml`, `/search/validate`, error bodies equal to Rails
  (title-mode internals removed); byte goldens in
  `internal/records/search/golden_test.go` and `pubid_test.go`.
- Index requests: `TestSearchIndexRequests` replays the 38 emma-index
  requests the Rails app made (`index_requests.tsv`); `TestStatusMatrix4`
  replays 120 status/redirect cases for anonymous, test_adm and test_dso_1.
- Partner flags off (`TestSearchPartnerFlags`): no partner records,
  repository filter entries, logos or retrieval links.
- Injection: search terms reach emma-index only as encoded query values;
  only allow-listed parameter names are sent (`TestSearchInjection`,
  `TestQuery`); the search_call `like` filter is a bind parameter with
  LIKE wildcards escaped.
- Selectors: every block of `docs/selectors/4.md` matches
  (`TestSelectors4`).
- axe-core 4.x (wcag2a, wcag2aa, wcag21a, wcag21aa, wcag22aa): 0 violations
  on 12 pages at 100%, 200% and 400% (search results title/file, page 2,
  advanced, no terms, index error, empty results, test_dso_1,
  test_staff_1, search_call list and show):
  `NODE_PATH=<npx cache>/node_modules CHROMEDRIVER=<chromedriver> node testdata/contract/axe_slice4.js http://localhost:8099 787258272`.
- Reflow: `reflow_check.js` with `REFLOW_PAGES=search` reports 0 problems
  on the 7 slice 4 pages at 1280x1024, 960x540, 640x512 and 320x256.
- Rails system tests against Go (`APP_HOST=http://localhost:8099
  DBNAME=emma_go_test bin/rails test test/system/search_test.rb
  test/system/search_calls_test.rb`): 5 of 13 pass; the 8 failures are
  the pending causes 1 and 2 below. The same files against Rails: 8 of 13 pass
  (IA/ACE downloads fail with archive.org 500, OpenAlex has no retrieval
  link, index/direct title search fail on a file count).

### Checks pending

1. **Rails system tests, port-dependent assertions**: `search - index -
   title search` and `search - direct - title search` compare
   `http://localhost/search?title=man` with `http://localhost:8099/...`.
   Serve Go on port 80 (`sudo setcap cap_net_bind_service=+ep ./emma`,
   `SERVERPORT=80`) and rerun
   `APP_HOST=http://localhost DBNAME=emma_go_test bin/rails test test/system/search_test.rb test/system/search_calls_test.rb`.
2. **Rails system tests needing slice 8**: the six signed-in download
   tests sign in from a fresh session, land on `/home/dashboard` and expect
   its "Signed in" flash. Rerun after slice 8.
3. **Partner downloads** (IA, ACE, BiblioVault retrieval) are slice 7; the
   links and probes are rendered, the retrieval routes are not served yet.
4. **Full reflow run** (`REFLOW_CHECK=true ... go test ./app -run TestReflow
   -timeout 40m`) over all slice 1 to 4 pages; only the slice 4 pages were
   run here.
5. **Keyboard-only pass** (manual): Tab / Shift+Tab / Enter / Space /
   Escape on a Go server started with
   `DEPLOYMENT=local EMMA_TEST_SIGN_IN=true SERVERPORT=8099 IA_ENABLED=true ACE_ENABLED=true BV_ENABLED=true EMMA_INDEX_URL=http://localhost:8082 INGEST_API_KEY=seed-key`
   and emma-index seeded with `testdata/contract/seed_index.sh`:
   - signed out: `http://localhost:8099/search/advanced` (skip-nav to the
     search form, search type menus, add/remove row controls, clear
     buttons, Search button enabled after typing, More/Less filters
     toggle, every Select2 filter menu, Reset);
     `http://localhost:8099/search?title=man` (item toggles in the number
     column, part/format/file section toggles, record popups (Escape
     closes), help popups, results-mode menu, NEXT/PREV/FIRST links,
     previous/next record buttons); `http://localhost:8099/search?title=man&page=2`;
     `http://localhost:8099/search/direct?title=man` (retrieval links
     announce "You must sign in"); `http://localhost:8099/search?title=man&repository=bogus`
     (error flash reached and dismissed);
   - as test_dso_1 (`/users/sign_in_as?id=test_dso_1@one_university.edu`):
     `http://localhost:8099/search/direct?title=man` (EMMA link, ACE probe
     and Download button, BiblioVault link);
   - as test_staff_1: `http://localhost:8099/search/direct?title=man`
     (role-failure message);
   - as test_adm: `http://localhost:8099/search_call` (table, sort toggles)
     and `http://localhost:8099/search_call/787258272`.
6. **SEARCH_SAVE_SEARCHES policy**: IDS Network decision on enabling,
   retention and the user link (above) before setting it to true.

### TODO markers for section 9 questions

- `TODO(Q1)/TODO(Q2)` in `app/app.go` (`newSearchDeps`): emma-index is
  called server to server with `X-API-Key` and `X-Gateway-Auth`; its
  gateway definition and other callers are open.
- Q3/Q4 (partners) unchanged: partner records stay behind their flags.

Maintainer validation, slice 4 (2026-12-09): emma-index seeded with
seed_index.sh; search, advanced search, direct search, search_call pages
checked in the browser; keyboard-only pass done; 200%/400% spot checks
passed. Header issue found (account controls should stay upper right at
all widths), fixed in slice 5 as an earlier-slice edit. Deferred: port-80
system tests and signed-in download tests (after slice 8), partner
retrieval (slice 7), full reflow run, SEARCH_SAVE_SEARCHES policy (go-live).

---

## Slice 5: Uploads

- **Status:** done
- **Date:** 2026-12-10

### Rails files translated

- Routes: the `/upload` routes of `config/routes.rb` except the bulk ones
  (index, list_all/list_org/list_own, show_select/show, new/create,
  edit_select/edit/update, delete_select/delete/destroy, bulk_reindex,
  renew, reedit, cancel, check, upload, admin, records) and
  `GET /download/:id`.
- Controller: `upload_controller.rb` with `upload_concern.rb`,
  `ingest_concern.rb`, `aws_concern.rb` and the ModelConcern /
  ResponseConcern / SerializationConcern parts it uses.
- Models: `upload.rb` and `upload/*.rb` (workflow, emma data, file,
  render, search methods), `workflow.rb`, `upload_workflow.rb`,
  `upload_workflow/single.rb`, `single/{create,edit,remove}.rb`; record
  concerns `emma_identification`, `emma_data`, `searchable`, `sortable`;
  `file_naming.rb`, `file_format/*`, `file_uploader.rb`, the Shrine
  configuration and `lib/ext/shrine` upload endpoint / uploaded file;
  `Field::Property` normalization for the upload configuration.
- Services/records: `ingest_service/**` (put/delete/get records, 202/207
  handling, `parse_create_errors` / `parse_delete_errors`),
  `app/records/ingest/**` (IngestionRecord, IdentifierRecord),
  `aws_s3_service/**` (client, buckets, listing).
- Views/decorators: `app/views/upload/**` (except bulk_* and api_migrate),
  `upload_decorator.rb`, `uploads_decorator.rb`, `upload/_table`,
  `layouts/_menu_page`, `aws_helper.rb`.
- Locales (read, verbatim): `record/upload.en.yml`, `page.en.yml` upload
  section, `term.en.yml` upload/ingest/layout.menu, `workflow.en.yml`,
  `format/*.en.yml`, `env_var.en.yml` upload variables.
- Tests: `test/controllers/upload_controller_test.rb` (status matrix),
  `test/models/upload_test.rb` (`TestUploadValid`), fixtures
  `uploads.yml`, system test `uploads_test.rb`.

### Go packages added

`internal/fileformat` (FileNaming tables, metadata extraction),
`internal/storage` (Shrine FileData, cache/store, file system and S3
backends, presigned URLs, promotion), `internal/s3fake` (test S3 server),
`internal/services/awss3`, `internal/records/upload` (field configuration,
ordered EMMA metadata with parse/merge, submission ids, state groups),
`internal/data/uploads*.go` + `queries/uploads.sql` (sqlc),
`internal/records/ingest`, `internal/services/ingest`,
`internal/workflow/upload` (state machine), `internal/views/upload`,
`handler/upload.go`, `handler/upload_write.go`, `app/uploads.go`,
`static/extra/upload-status.js` (copied into `static/assets`),
`docs/selectors/5.md`, `testdata/golden/5/`,
`testdata/contract/{record_slice5.sh,record_slice5_writes.sh,axe_slice5.js}`.

### Edits to earlier slices

- `app/app.go`, `app/routes.go`: `newUploadDeps`, UploadController routes,
  `Deps.Uploads`; `handler/handler.go`: `Deps.Uploads`.
- `internal/config`: `UploadConfig` (variables in the README) and
  `ErrNoBucket` (staging/production refuse to start without `AWS_BUCKET`
  and `AWS_REGION`); `app/gateway_test.go` deployed settings.
- `internal/paths`: upload and download helpers.
- `internal/data/models.go`: `Uploads`; `internal/testdb` loads
  `uploads.yml` (ERB emulated: fixed submission ids, `RWL` title prefix,
  `pg2148.epub`).
- `internal/authz`: `UploadRecord`; `internal/auth`:
  `Guards.AuthenticateDownload` (upload-only users are refused).
- `internal/web`: `/upload/upload` multipart bodies are not parsed by the
  method-override and CSRF middleware (the handler streams them; the token
  comes in `X-CSRF-Token`).
- `internal/views/search`: exported `MetadataPairs`, `EnumLabel`,
  `PaginationParts` for the upload pages.
- Account and org show pages: `.account-section.uploads-section` and
  `.org-section.uploads-section` (deferred by slices 2 and 3);
  `internal/views/account` `ShowPage.After`.
- Layout (slice 1, maintainer finding from slice 4): `layout.css` header
  grid keeps the account controls at the upper right on the logo row at
  every width/zoom; the tagline and deployment notice wrap below; long
  account names and flash lines wrap at 320 CSS px. `reflow_check.js`
  asserts it (check (d)) and covers the slice 5 pages.
- `app/auth_test.go`: test servers use a temporary `SHRINE_STORAGE_DIR`.
- `Makefile`: `make assets` keeps the Go-only `static/extra` files.

### Decisions and deliberate differences

1. Scope (maintainer): bulk upload routes, SubmissionService and the
   form's Lookup button are slice 6; `/retrieval` and `/probe_retrieval`
   are slice 7; `/upload/api_migrate` is dropped (no route, code or links).
2. Storage: file system on a local instance unless
   `SHRINE_CLOUD_STORAGE=true`; S3 always in staging/production. No public
   ACLs; `GET /download/:id` redirects to a presigned URL
   (`DOWNLOAD_EXPIRATION`) or streams the local file (Rails redirected to
   the server file path with file system storage). `/upload/records`
   `file_url` is `<base>/download/<sid>` instead of the S3 public URL
   (TODO(Q7)); Rails `/upload/records` and `/upload/admin` failed with file
   system storage (404); Go answers them.
3. `UPLOAD_MAX_SIZE` (new): enforced while the file streams in (413).
   Storage ids are 32 random hex digits plus the sanitized extension.
4. EPUB/DAISY metadata extraction matches Rails (maintainer decision): the
   upload endpoint returns only `{"dc_format": ...}` because the Rails
   extraction fails on Ruby 3.4 (archive-zip `ArgumentError`, rescued) —
   a known Rails defect.
5. Only configured `emma_data` field names are accepted as metadata
   (Rails stored any unknown parameter in `emma_data`).
6. `DELETE /upload/destroy/:id` checks `authorized_self_or_org_manager`
   for each record before removing anything (Rails removed first and then
   reported "no authorization"). A failed workflow reports its reasons in
   the flash (Rails reported the method name, e.g. "Could not remove EMMA
   entry: destroy_records").
7. A submission whose file fails validation is rejected (Rails ignored the
   failed `update` and continued with the stale record).
8. The OAuth `access_token` / `refresh_token` of the user record in the
   upload JSON are always null.
9. Accessible uploader: `#upload-status` (`role=status`,
   `aria-live=polite`) and `#upload-alert` (`role=alert`) next to
   `.uploaded-filename`, fed by `upload-status.js` from the uploader's DOM
   changes (the compiled Rails bundle is unchanged). Checkbox lists
   (language, format features, ...) no longer use `role=listbox/option`
   (axe nested-interactive); the list icons are 24x24 targets.
10. Partner submission queues are not written (all submissions are
    EMMA-native; `Upload::SELECT_REPO` is false). TODO(Q3)/TODO(Q4).

### Checks passed (run during the transformation)

- `cd go && go build ./... && go vet ./... && go test ./...` with
  `DB_URL` (emma_go_test) and without.
- Golden comparisons with Rails recordings: FileNaming tables, upload field
  configuration (`Model.configuration_fields(:upload)`), `parse_emma_data`
  (7 cases), Ingest request bodies (create, update, delete: byte-equal),
  the workflow rows after new/upload/create/edit/update/cancel/delete
  (`internal/workflow/upload`), list/show JSON and XML for six users
  (`TestGoldenUploads`), the GET status matrix (378 rows less the
  deliberate records/admin/download rows, `TestStatusMatrix5`), the HTTP
  write sequence with flashes and the Uppy response (`TestUploadWrites`),
  authorization (`TestUploadAuthorization`), the size limit
  (`TestUploadTooLarge`), S3 against the fake S3 server
  (`internal/storage`), selectors (`TestSelectors5`).
- Reflow (`REFLOW_CHECK=true ... go test ./app -run TestReflow`): every
  slice 1-5 page at the four viewports, TOTAL 0, including the new header
  controls check.
- axe-core (`AXE_CHECK=true ... go test ./app -run TestAxe5`, wcag2a/2aa/
  21a/21aa/22aa) on the slice 5 pages and the account/org show pages at
  100/200/400%: TOTAL 0.
- Rails system tests against Go (`APP_HOST=http://localhost:8099
  DBNAME=emma_go_test SERVICE_INGEST_*=http://localhost:8082 bin/rails test
  test/system/uploads_test.rb`, Go on file system storage with a local
  emma-index): 19 of 38 pass; the 19 failures are pending causes 1 and 2.

### Checks pending

1. **Rails system tests, port-dependent assertions** (15): the tests
   compare `http://localhost/upload/...` with `http://localhost:8099/...`.
   Serve Go on port 80 and rerun with `APP_HOST=http://localhost`.
2. **Rails system tests needing slice 8** (4): after a redirect the tests
   expect the dashboard's flash notice (show member/admin, list_all member,
   list_org admin).
3. **Real S3**: run against a staging bucket with IAM credentials
   (`SHRINE_CLOUD_STORAGE=true AWS_BUCKET=... AWS_REGION=...`): upload,
   submit (cache-to-store CopyObject), download redirect, admin listing.
4. **Gateway upload limits (TODO(Q1))**: request body size and timeouts
   for `/upload/upload` at the Tyk gateway must allow `UPLOAD_MAX_SIZE`.
5. **Keyboard-only pass** (manual) on a Go server started with
   `DEPLOYMENT=local EMMA_TEST_SIGN_IN=true SERVERPORT=8099
   EMMA_INDEX_URL=http://localhost:8082 INGEST_API_KEY=seed-key
   SHRINE_STORAGE_DIR=/tmp/emma-go-storage`, signed in as
   test_dso_1@one_university.edu:
   `http://localhost:8099/upload/new` (Tab to "Select file", Enter/Space
   opens the picker, the status region announces the upload, field-group
   radios, checkbox lists, submit), `/upload/edit/336732200`,
   `/upload/delete/220024780` (More toggle, Delete),
   `/upload/list_own` (state-group links, edit/remove icons),
   `/upload/show_select` (Select2 menus), `/account/show/934429272` and
   `/org/show/980190962` as test_adm (uploads panel toggle).

### TODO markers for section 9 questions

- TODO(Q1): upload size/timeout limits at the gateway (`handler/upload_write.go`).
- TODO(Q2): emma-index server-to-server calls (`app/uploads.go`).
- TODO(Q3)/TODO(Q4): partner submission queues (`internal/services/awss3`).
- TODO(Q7): APTrust consumer of `/upload/records` (`handler/upload.go`).

### Slice 5: rework (2026-12-10)

Reopened with five problems found by the maintainer. Status stays
`built, validation pending`.

Problems and fixes:

- **(a) Every submit failed: unset menus sent their label.** emma-index
  rejected `dc_rights`, `dc_type`, `rem_source`, `rem_textQuality` and
  `rem_status` with `'(unset)' is not one of the allowed values`. Cause:
  `internal/views/upload/form.go` built the `(unset)` option with
  `htmlx.Attrs.Set("value", "")`, and `Set` drops empty values, so the
  option had no `value` attribute and the browser submitted its text. Fix:
  the value attribute is always written (`value=""` for `(unset)`, as Rails
  renders it), and `UploadHandler.workflowParameters` (`handler/upload.go`)
  also leaves out a value equal to the `(unset)` label (a form still open
  from before the fix), next to the existing rule that blank values are
  left out. The other forms were checked: org and account forms (templ,
  `value={ o.Value }`) already wrote `value=""` and `modelParams` drops
  blanks; the enrollment forms have no menus. No change there.
- **(b) Failed submit on /upload/new went to /home/welcome (404), nothing
  logged.** Fix (`handler/upload_write.go`): a failed create logs
  `WARN upload create failed` with `err` (emma-index's messages when
  indexing failed), `submission_id` and `db_id`, and an HTML form submission
  returns to `/upload/new` (302) with the failure flash, as a failed update
  returns to the edit form. The draft is removed by the workflow when
  indexing fails (add_to_index), so the form starts a new one. XHR/JSON/XML
  responses are unchanged. A failed update logs the same WARN line.
- **(c) /home/welcome and /home/dashboard answered 404.** Placeholder pages
  (`handler/home_placeholder.go`, registered in `app/routes.go` with the
  `modelPage("home")` chain): the layout with the flash, one h1 from
  `emma.page.home.action.<action>.title`, a short sentence and links to
  Search, Uploads and Account. The dashboard requires sign-in
  (authenticate_user!). No JSON/XML formats and no root route.
  `TODO(slice 8)`: replace with the HomeController translation.
- **(d) Checkbox lists overflowed their box with bullets.** Cause: the Rails
  stylesheet styles the list as `ul[role=listbox]`, and slice 5 removed that
  role (axe nested-interactive). Fix (`internal/views/layout/layout.css`):
  the same rules for `.form-fields .menu.multi > ul` (grid, `max-height:
  20vh`, `overflow-y: auto`, `overscroll-behavior: contain`, `resize:
  vertical`, `li` `display: contents`, `list-style: none`), no roles added.
  Also found: the Remediated Aspects list (Rails `max-height: unset`) ran
  past its 66.7vh container at 200%/400% zoom; it now scrolls within it.
- **(e) Uppy showed raw internal messages.** Causes: a failed
  `POST /upload/upload` for a draft that no longer exists (after Back) was
  redirected; the XHR followed to an HTML page with status 200 and Uppy
  reported `@uppy/xhr-upload expects a JSON response...`; other failures
  were `{"error": ...}`, which the uploader showed as raw JSON. Fix: the
  endpoint never redirects; every failure is `{"message": "<sentence>"}`
  (404 `This form has expired. Please reload the page.` for a missing
  draft, 409 with the same text when the draft no longer accepts a file,
  401 `Your session has ended. Please sign in again, then reload the
  page.`, 403 with the authorization message, 400/413/500 with the existing
  texts), which the uploader shows (`shared/uploader.js` reads
  `resp.message`). `static/extra/upload-status.js` (Go-only) replaces any
  failure response that is not such JSON (a gateway error page, a redirect)
  with a plain message before the uploader reads it, so raw HTML is never
  inserted into the flash. The success body is unchanged.

Edits outside slice 5 code: `app/routes.go` and
`handler/home_placeholder.go` (slice 8 placeholder pages, required by
problem (c)); `internal/views/layout/layout.css` (slice 1 stylesheet, the
checkbox-list and placeholder-link rules).

Tests added or changed:

- `app/menus_test.go` `TestUnsetMenuOptions`: on /upload/new,
  /upload/edit, /org/new, /org/edit, /account/new, /account/edit,
  /enrollment/new and /enrollment/edit every `<option>` has a value
  attribute, the `(unset)` option has `value=""`, and the data a browser
  would submit contains no `(unset)` (fails without the fix).
- `app/index_integration_test.go` `TestUploadAgainstEmmaIndex`: the real Go
  emma-index (`internal/index/app` with `pgstore`) on a scratch database
  migrated with `emma-index migrate` (skips without `DB_URL` or CREATEDB).
  Through the rendered forms (submitted as a browser builds them), with the
  five menus left unset: create (302, flash, record in emma-index via
  `/recordGets` without those fields), update (303, new title indexed),
  remove (303, flash, record gone); a stale `(unset)` value is left out; a
  value emma-index rejects returns to `/upload/new` with emma-index's
  message and logs the WARN line with the submission id. No recordings.
- `app/upload_test.go` `TestUploadEndpointMessages`: expired draft 404,
  signed out 401, too large 413, each a JSON message with no Location.
- `app/home_placeholder_test.go` `TestHomePlaceholders`.
- `testdata/contract/reflow_check.js` check (e): in `.form-fields` no field
  box overlaps another, no content is painted above/below its field box or
  over another field unless a box inside the field scrolls or clips it, and
  no checkbox-list item shows a bullet; the placeholder pages were added.
  `TestLayoutStylesheet` expects the `.menu.multi > ul` rule.
- `testdata/contract/axe_slice5.js`: the placeholder pages were added.
- `testdata/contract/uppy_messages.js` (new browser check): expired draft,
  gateway HTML 413, gateway JSON 502, redirected upload and a normal upload.

Checks rerun:

- `cd go && go build ./... && go vet ./... && go test ./...` with `DB_URL`
  (emma_go_test) and without: passed.
- Reflow (`REFLOW_CHECK=true go test ./app -run TestReflow`), all slice 1-5
  pages plus the placeholders at the four viewports: TOTAL 0. Before the CSS
  fix the new check reported the Language list items over the following
  fields on /upload/new and /upload/edit.
- axe-core (`AXE_CHECK=true go test ./app -run TestAxe5`, wcag2a/2aa/21a/
  21aa/22aa) including the placeholder pages at 100/200/400%: TOTAL 0.
- `uppy_messages.js` against a local Go server: 5 of 5 passed (plain
  messages, no markup executed, normal upload completes).

Problems not fixed: none.

Pending (maintainer), in addition to the slice 5 pending checks above:

1. Keyboard-only pass on /upload/new and /upload/edit/336732200 (Tab
   through the checkbox lists: the box scrolls to the focused checkbox, no
   item is hidden under the next field) and on /home/welcome and
   /home/dashboard.
2. Manual browser check of (a)/(b) against a local emma-index: submit
   /upload/new and /upload/edit/336732200 with menus unset (emma-index logs
   accepted=1); a rejected submission shows the flash on the form and EMMA
   logs `upload create failed`.
3. Uppy retries a failed upload request (four 404 requests for an expired
   draft are logged); this is the bundled Uppy default and was not changed.
4. Slice 8 replaces the placeholder pages.

Maintainer validation, slice 5 (2026-12-10): keyboard pass and header
check done; end-to-end check found unset menus sent '(unset)' to
emma-index, unlogged index failures, overflowing checkbox lists and raw
Uppy errors; all fixed in the slice 5 rework and rechecked (new upload
with unset menus indexed and found in search, edit saves, lists scroll
inside their boxes, welcome/dashboard placeholders). Deferred: real S3
bucket and gateway upload limits (go-live), port-80 and slice 8 system
tests.

---

## Slice 6: Manifests and bulk

- **Status:** done
- **Date:** 2026-12-11

### Rails files translated

- Routes: the `/manifest` and `/manifest_item` routes of `config/routes.rb`
  (VIA_CREATE / VIA_UPDATE as in Rails; the commented-out
  start/stop/pause/resume routes stay out), `GET /manifest/:id` (301 to
  edit), ToolController's `get_job_result` only, and `/cable`
  (`config/cable.yml`, `app/channels/**`).
- Controllers: `manifest_controller.rb`, `manifest_item_controller.rb`,
  `concerns/manifest_concern.rb`, `concerns/manifest_item_concern.rb`,
  `concerns/import_concern.rb` (data only), `tool_controller.rb#get_job_result`.
- Models: `manifest.rb`, `manifest_item.rb` and `manifest_item/*`
  (config, field_methods, status_methods, emma_data, file_data, assignable,
  validatable), `job_result.rb`; `Record::Assignable#normalize_attributes`
  for manifest items.
- Services: `lookup_service/**` (WorldCat SRU, Google Books, Crossref,
  request/response/data, merge_data/blend_data), `submission_service/**`
  (batch/slice steps cache, promote, index, entry), `ingest_service` use.
- Jobs and channels: `lookup_job.rb`, `submit_job.rb`,
  `application_job/**` (response templates), `application_cable/**`,
  `lookup_channel.rb`, `submit_channel.rb`.
- Views and decorators: `app/views/manifest/**`, `app/views/manifest_item/**`,
  `manifest_decorator.rb`, `manifests_decorator.rb`,
  `manifest_item_decorator.rb`, `manifest_items_decorator.rb`,
  `base_decorator/{grid,lookup,submission}.rb` (grid editor, remit page,
  lookup and submission monitor modals), `manifest/_table` (account and org
  show pages), the entry form's Lookup button.
- Locales: `bulk.en.yml`, `page.en.yml` (manifest, manifest_item),
  `term.en.yml` (manifest, manifest_item), `service.en.yml` (lookup,
  submission), `record/*.en.yml` (manifest, manifest_item).
- Fixtures: `manifests.yml` (UUID v5 ids as ActiveRecord::FixtureSet
  identify), `manifest_items.yml`, `job_results.yml`.
- Tests: `test/models/manifest_test.rb`, `manifest_item_test.rb`,
  `job_result_test.rb` (internal/data/manifests_test.go);
  `test/controllers/manifest*_test.rb` (status matrix and writes);
  `test/system/manifests_test.rb` (run against Go, below).

### Go packages added

- `internal/data`: `ManifestModel`, `ManifestItemModel` (column registry,
  normalized assignment, backups, save/cancel), `JobResultModel`; sqlc
  queries `manifests.sql`, `manifest_items.sql`.
- `internal/records/manifest`: database field configuration,
  `normalize_attributes` (field_error), EnumType casting, Ruby date parsing,
  `update_status!` and the status predicates.
- `internal/cable`: ActionCable server protocol on
  `github.com/coder/websocket` v1.8.16 (CVE scan: none), owner-only delivery,
  PostgreSQL LISTEN/NOTIFY broadcaster.
- `internal/services/lookup`, `internal/services/submission`.
- `internal/jobs`: `LookupWorker`, `SubmitWorker`, `LookupChannel`,
  `SubmitChannel`, `JobOwner`.
- `internal/views/manifest`: pages, grid, remit page, modals, JSON/XML.
- `internal/csvsafe`: CSV formula neutralizing (no server CSV is written
  today; the export is built in the browser).
- `handler/manifest.go`, `manifest_item.go`, `manifest_support.go`;
  `app/manifests.go`.
- `static/extra/manifest-a11y.js` (Go only, below).

### Edits to earlier slices

- `jobs.NewClient` takes the bulk job dependencies (registers the
  `normal` and `submit_normal` queues); `app.New` creates them before the
  River client and completes them after the upload dependencies;
  `Application.StartBackground` starts River and the cable listener.
- `layout.Options.Modals`: page modals after the footer (layout.templ).
- Account and org show pages: the `.manifests-section` table after the
  uploads section.
- Upload form: Lookup button and modal when a lookup service is enabled.
- `UploadHandler.storeReader` (shared by the manifest item upload).
- `config`: `MANIFEST_IMPORT_MAX_SIZE`, `MANIFEST_IMPORT_MAX_ROWS`,
  `DEBUG_CABLE`, `DEBUG_JOB`.
- testdb loads the manifest fixtures; `TestNoDroppedRoutes` covers
  `/upload/bulk*`, `TestUpdateRoutesNoRawPost` covers `/manifest/update`
  and `/manifest_item/bulk/fields`.

### Decisions and deliberate differences

1. UploadController's experimental `/upload/bulk*` routes are not
   translated (no routes, no code); `/upload/bulk_reindex` stays (slice 5).
2. Lookup services: WorldCat, Google Books and Crossref behind
   `WORLDCAT_ENABLED`, `GOOGLE_ENABLED` (the slice 1 name; the plan said
   GOOGLE_BOOKS_ENABLED) and `CROSSREF_ENABLED`, all false by default, keys
   `WORLDCAT_API_KEY`, `GOOGLE_API_KEY`, `CROSSREF_API_KEY`; without an
   enabled service no Lookup button or modal is rendered. Crossref's mailto
   is `CONTACT_EMAIL` (Rails sent a UVA address). TODO(Q5).
3. Rails defects fixed: `POST /manifest_item/bulk/update/:manifest` is
   accepted (Rails: no route) and bulk update works (Rails: PG "operator
   does not exist: json = json"); `DELETE /manifest_item/destroy` works
   (Rails: 500); `ManifestController#update` falls back to
   `/manifest/edit_select` (Rails: `/org/edit_select`); `get_job_result`
   accepts `?column=output|error|diagnostic` (other values 400).
4. Job results (`/manifest/get_job_result`, `/tool/get_job_result`) need
   sign-in and the get_job_result ability, and are given only to the user
   who started the job (404 otherwise; Rails answered `null` with 200 for
   any job id). The owner comes from the River job arguments (or the batch
   record), so a result is available while River keeps the job (24 hours).
5. Record access: an item list, item, removal page, grid, save, cancel or
   submission of another organization's manifest answers 404 / is refused
   (Rails checked only the model ability on several of them); for an
   administrator the item list shows the manifest's items (Rails listed
   every item).
6. Cable messages are delivered only to subscriptions of the job's user
   (stream ids alone are not trusted); submission requests are refused
   unless the user owns the manifest or belongs to its organization;
   `submission_control` is logged and not answered (Rails: not
   implemented). A message whose JSON is 7800 bytes or more carries a
   `data_url` (the notification payload limit is 8000 bytes).
7. Submission is retry-safe (SubmitJob, 3 attempts): submission ids are
   kept once assigned (Rails regenerated them), a stored file is not
   promoted again, indexing is an upsert, the entry step reuses the Upload
   of the submission id, and an item that fails after indexing is removed
   from the index again. The COMPLETE message is sent by the last worker to
   finish (batch record in job_results), replacing the GoodJob batch
   callback.
8. `save` is one transaction: a validation failure (e.g. a file below
   `FILE_UPLOAD_MIN_SIZE`) saves nothing (Rails saved the rows before the
   failing one). The 400 and its X-Flash-Message are as in Rails.
9. Kept from Rails: `finish_edit` / `row_update` answer `pending: {}` and
   `problems: {}` (Rails' `pending_items_hash` always returned an empty
   hash); an unparseable date is assigned as nil without a field error;
   imported rows are normalized twice (import_transform! and
   bulk_item_data), so an imported repository leaves no field error; the
   manifest_item edit/delete and bulk new/edit/delete pages answer 404
   ("Missing template"; Rails 404/500).
10. Imports: `MANIFEST_IMPORT_MAX_SIZE` (413) and `MANIFEST_IMPORT_MAX_ROWS`
    (422), per-row errors "Row N: ..."; only the posted data is read (the
    `src` parameter of ImportConcern#fetch_data, a server path or URL, is
    ignored). The JS body sent as `Content-Type: multipart/form-data`
    without a boundary is read as a form, as Rails did.
11. Markup (WCAG 2.2 AA, `docs/selectors/6.md` keeps every JS/test hook):
    grid checkbox lists keep `ul[role=listbox]` / `li[role=option]` (the
    grid's CheckboxGroup selects them; unlike the slice 5 entry form);
    grid cells have no `aria-labelledby` (axe label-content-name-mismatch);
    the hidden status header cells carry `data-readonly` as in Rails; the
    row control label is interpolated ("Controls for row 3"; the template row: "Controls for a new row"); the
    submission monitor and item list are focusable labelled regions; the
    status cells wrap instead of scrolling; 24px list icons; the item pages
    use the bulk upload help topic (Rails' toggle had no name);
    `#submission-announce` and `static/extra/manifest-a11y.js` (Go only:
    names for the lookup modal's generated fields and radios,
    announcements of submission step changes; the counts, lookup status and
    comm status are polite live regions). The modal close controls are
    buttons.

### Checks passed (run during the transformation)

- `cd go && go build ./... && go vet ./... && go test ./...` with and
  without `DB_URL`.
- Rails recordings (`testdata/contract/record_slice6.sh`,
  `record_slice6_writes.sh`; Rails test env on :3999):
  `TestStatusMatrix6` (612 GET rows; deliberate differences 4 and 5
  skipped), `TestGoldenManifests` (lists, show, item list, item JSON/XML
  for 6 users), `TestManifestWrites` (31 recorded write steps; differences
  3, 4, 8 asserted), `TestNormalize` (42 recorded cases), `TestFieldConfig`,
  `TestRequests` (lookup request normalization, WorldCat CQL, services_for,
  blend_data recorded from Rails).
- `TestSelectors6` (`docs/selectors/6.md`).
- `TestManifestRoutes` (handler): every slice 6 route in config/routes.rb
  matches its chi route for each Rails method (VIA_CREATE save/cancel
  included), each named helper in `internal/paths` resolves to it, and
  methods Rails does not route (GET save/cancel, POST update and
  bulk/fields, GET destroy) do not match.
- `TestCableProtocol`, `TestCableLookupOwnerOnly` (R2: another user on the
  same stream receives nothing; job result 404 for them),
  `TestCableSubmission` (STARTING, STEP cache/promote/index/entry, DONE,
  COMPLETE; entries created), `TestSubmitJobRetrySafe` (R3: worker run
  twice), `TestSubmitEntryFailureUnindexes`, `TestManifestImportLimits`
  (R1), `TestCell` (csvsafe), `TestManifestSubmitAgainstEmmaIndex` (R4:
  real emma-index, every menu field unset in at least one row).
- Browser, unmodified Rails JS against Go (`DEPLOYMENT=local
  EMMA_TEST_SIGN_IN=true SERVERPORT=8097 DB_URL=.../emma_go_test`): cable
  connects, LookupChannel and SubmitChannel subscriptions confirmed; a grid
  cell edit is saved (start_edit/finish_edit); no console errors.
- axe-core (`testdata/contract/axe_slice6.js`, server with
  `WORLDCAT_ENABLED=true`): 21 pages at 100/200/400% including the
  monitor and lookup modals open and the entry form's Lookup button:
  TOTAL 0.
- `reflow_check.js` on the 8 manifest pages at the four viewports: TOTAL 0.
- Rails `test/system/manifests_test.rb` against Go (`APP_HOST=http://localhost:8097
  DBNAME=emma_go_test bin/rails test test/system/manifests_test.rb`):
  40 runs, 22 pass, 18 fail: 16 port-dependent (pending 1), 2 expect the
  dashboard flash (slice 8). On Rails itself the same file's grid tests
  loop on `fill_cell "Description"` and the remit test fails resolving the
  staging ingest host.

### Checks pending

1. **Rails system tests on port 80**: serve Go on port 80 and rerun
   `APP_HOST=http://localhost DBNAME=emma_go_test bin/rails test test/system/manifests_test.rb`
   (the 16 port-dependent failures); the 2 dashboard flash tests need
   slice 8.
2. **Keyboard-only pass** (manual) on a Go server started with
   `DEPLOYMENT=local EMMA_TEST_SIGN_IN=true SERVERPORT=8097 WORLDCAT_ENABLED=true EMMA_INDEX_URL=http://localhost:8082 INGEST_API_KEY=seed-key`
   as test_dso_1 (`/users/sign_in_as?id=test_dso_1@one_university.edu`):
   - `http://localhost:8097/manifest/edit/4b4387f3-0755-5de4-a5a6-ffd36b4a40f5`:
     Tab into the grid; arrow keys move between cells; Enter edits a cell,
     Escape leaves it; in a Language cell Space toggles a checkbox; the
     row Lookup / Delete / Insert buttons are announced with their labels;
     the column and row expanders toggle; title Edit / Change / Cancel;
     Save and Cancel; Import opens the file chooser.
   - the same page, Lookup button of row 1: the modal takes focus, Tab
     stays inside it, the terms field and Lookup button work, the
     progress is announced, Escape and Cancel close it and focus returns
     to the button.
   - `http://localhost:8097/manifest/new`: the first cell edit creates the
     manifest (Save enabled).
   - `http://localhost:8097/manifest/remit/4b4387f3-0755-5de4-a5a6-ffd36b4a40f5`:
     the select-all checkbox, item checkboxes, Start, Results (monitor
     modal: focus, Diagnostics toggle, Close), the count changes and step
     status changes are announced.
   - `http://localhost:8097/manifest/list_own`, `/manifest/edit_select`
     (Select2 menu), `/manifest/delete/4b4387f3-0755-5de4-a5a6-ffd36b4a40f5`
     (More toggle, Delete, Cancel).
   - `http://localhost:8097/upload/new` with the lookup enabled: the
     Lookup button and modal.
3. **Live lookup services**: with real keys (TODO(Q5)) run a lookup from
   the grid and the entry form for each service.
4. **Gateway** (TODO(Q1)): WebSocket upgrade on `/cable` through Tyk;
   import body size limits at the gateway.
5. **Multi-process cable**: two EMMA processes on one database: a lookup
   started on one is delivered by the other (LISTEN/NOTIFY).
6. **Real S3** submission (cache to store copy) as for slice 5.

### TODO markers for section 9 questions

- TODO(Q1): `/cable` WebSocket through the gateway (app/routes.go).
- TODO(Q5): lookup services and keys (app/manifests.go,
  internal/services/lookup).

### Slice 6: rework (2026-12-11)

Reopened with four problems found by the maintainer. Status stays
`built, validation pending`. The compiled Rails CSS/JS and the locale files
are unchanged.

Problems and fixes:

- **(a) /manifest/edit/<id>: no visible grid, pager squeezed (FIRST/PREV/NEXT
  one letter per line).** Cause: two `layout.css` rules. The slice 1 rework
  rule `.layout-content .label { overflow-wrap: anywhere }` also applied to
  the pager labels, and the slice 6 rule added `flex-wrap: wrap` to
  `.manifest-grid-container .pagination-controls`. The Rails pager is
  `width: min-content` (`feature/_pagination.scss`), so its min-content
  width became one letter: the pager measured 56x286 CSS px (Rails, the
  recorded page with the same CSS: 237x34). The grid itself kept its normal
  size (about 1171x342 at 1280 px) but started below the 286 px pager, out
  of the first screen. The same squeeze affected every pager (search,
  upload and manifest lists). Fix (`internal/views/layout/layout.css`):
  pager labels and icons keep their words (`overflow-wrap: normal;
  white-space: nowrap`); the slice 6 rule wraps only the button tray, so
  the pager stays one row as in Rails. At 1280x720, 1366x768 and 1536x864
  the pager is 237x34 and the grid starts 16 px under the button row.
- **(b) Flash messages: close button not reachable with Tab, Escape and
  click-away unreliable, no status/alert distinction.** Causes: the floating
  flash comes before `<main>` in the DOM and `shared/flash.js` returns
  focus to the control that caused the message (`refocus`, e.g. the Lookup
  or Export button), so Tab moved on into the page and never reached the
  close button; the Escape and mouse-down handlers of `shared/flash.js` are
  bubble-phase window listeners, which the grid, nav groups, modals and
  fields stop or consume; every message was `role="alert"`; the generated
  close button had no `type` and its only name was "✖". Fix: server
  messages are rendered `role="status"` (notice) / `role="alert"` (alert)
  (`layout.templ`, `FlashMessage.Role`), the container carries
  `data-closer-label` (`en.emma.term.popup.close.label`, "Close"); a Go
  layout script `internal/views/layout/flash.js` (embedded, inline after the
  bundle on full and modal layouts, like `layout.css`) sets the roles on
  messages added by the JavaScript and re-announces new notices, makes each
  close button `type="button"` with the name; when a floating message
  appears while focus is elsewhere, the next Tab (or Shift+Tab) goes to its
  close button and Tab/Shift+Tab from there returns to the element that had
  focus (once per message; afterwards Tab is normal); Escape is handled in
  the window capture phase, so it closes the messages wherever focus is
  (form fields, the grid cell editor, modals) before the field/grid/modal
  sees it, and focus and any edit in progress stay; a mouse press outside a
  message closes them. With focus on the close button, closing uses the
  Rails close (focus returns via `refocus`); otherwise the messages are
  removed directly so `refocus` cannot pull focus away.
- **(c) Footer "Contact: emmahelp@virginia.edu" and other UVA values.**
  Pages were scanned for virginia.edu/uvacreate. Fixes: the footer contact
  is `CONTACT_EMAIL` with no locale fallback
  (`internal/views/layout/builder.go`); `PRODUCTION_URL` has no UVA default:
  `DEPLOYMENT=local` uses `http://localhost:$SERVERPORT`, other deployments
  refuse to start without it (`config.ErrNoProductionURL`) — this covers the
  "Switch to the production EMMA system" banner link, the enrollment
  "enroll" link and the retrieval links of new submissions; new
  `MAILING_LIST_EMAIL` / `MAILING_LIST_SITE` (default empty) replace
  `en.emma.mailing_list.*` and the enrollment pages leave the "You will
  also be subscribed to the ... email list" sentence out while unset
  (`handler/enrollment.go`); the mail sender is `MAILER_SENDER` only when
  set explicitly, else `CONTACT_EMAIL`, and the SMTP relay only an
  explicitly set `SMTP_DOMAIN` (the `env_var.en.yml` defaults are UVA's;
  without a relay no mail is sent) (`app/app.go`). README updated.
- **(d) Related-action links show plain bullets.** No change, as decided by
  the maintainer: the markup (`ul.page-actions > li.page-action >
  a.control`) and the computed style (3rem top margin, gray top border,
  `list-style-position: inside`, default link color) equal the recorded
  Rails pages (`testdata/golden/6/html`) loaded with the same CSS.

Edits outside slice 6 code (required by the problems): slice 1
`internal/views/layout/` (layout.css, layout.templ/_templ.go, page.go,
builder.go footer and flash label, style.go, new flash.js) and
`internal/config` (PRODUCTION_URL, MAILING_LIST_*); slice 2/3 `app/app.go`
mail sender/relay and mailing list wiring; slice 3 `handler/enrollment.go`;
slice 5 retrieval links now follow `PRODUCTION_URL` (no code change there).
Tests in earlier slices updated: `app/gateway_test.go` (deployed settings
set PRODUCTION_URL), `internal/config/config_test.go` (PRODUCTION_URL in the
deployed cases), `app/upload_test.go` (flash regex `role="status"`).

Not changed, and why: `help.en.yml` video walkthrough links
(avalon.lib.virginia.edu; help pages are slice 8); the search XML namespace
`https://emma.lib.virginia.edu/schema` (JSON/XML byte parity with Rails);
the `STAGING_URL` default (not rendered); `env_var.en.yml` and
`project.en.yml` (locale files stay verbatim; their UVA values are no longer
used for rendering or mail); the "Page 1" page count Go shows beside the
item count on the grid editor (Rails omits it; not listed).

Tests added or changed:

- `testdata/contract/reflow_check.js` check (f): every pager shows its links
  on one row, no taller than one row, no label broken inside a word; on the
  grid editor the grid is at least 90% of its container's width, shows the
  header row and a data row (or 65% of a viewport too short for that,
  400% zoom) and starts within 3rem under the button/pager row. New desktop
  viewports 1280x720, 1366x768 and 1536x864 for the manifest and search
  pages. Against the build before the fix: 18 problems (manifest edit and
  search pagers).
- `internal/views/layout/flash_test.go` `TestFlashMarkup`: roles by type,
  close label, script after the bundle on full and modal layouts.
- `testdata/contract/flash_check.js` + `app` `TestFlashKeyboard`
  (`FLASH_CHECK=true`): sign-in page alert and dashboard notice (roles, named
  `type=button` closer, Tab from a field/link to the closer and back, a
  further Tab moves on, Escape from the field closes and keeps focus); grid
  editor Export notice (role, Tab from the title Edit button to the closer
  and back, Enter on the closer keeps a focused element, Escape in the cell
  editor closes the message while focus and the typed text stay, a second
  Escape reaches the grid, click elsewhere closes). The check reverts its
  cell edit. Before the fix: 13 failures.
- `app/uva_test.go` `TestNoUVAAddresses`: 33 page renders (signed out,
  test_dso_1, test_man_1, test_adm) with no virginia.edu/uvacreate text
  except fixture user addresses; the mailing list sentence absent while
  unset and linked when `MAILING_LIST_EMAIL` is set.
- `internal/config` `TestNoUVADefaults`, `TestValidate` (PRODUCTION_URL
  missing in production/staging refuses to start).

Checks rerun:

- `cd go && go build ./... && go vet ./... && go test ./...` with `DB_URL`
  (emma_go_test) and without: passed. `golangci-lint --new-from-rev`:
  only goconst notes in test tables (as in the existing tests).
- `REFLOW_CHECK=true go test ./app -run TestReflow` (all slice 1-6 pages, 4
  zoom viewports plus the 3 desktop sizes, Tab pass): 1 problem, the new
  grid-height assertion at 320x256 CSS px (grid 183 px = 80vh less border
  and scroll bar, below one 318 px data row); the assertion was set to 65%
  of the viewport for that case, then the manifest pages: TOTAL 0.
- `FLASH_CHECK=true go test ./app -run TestFlashKeyboard`: 0 failures.
- axe-core (wcag2a/2aa/21a/21aa/22aa): `axe_slice6.js` (server with
  `WORLDCAT_ENABLED=true`), `axe_slice2.js`, `axe_slice3.js`,
  `axe_slice4.js`, `AXE_CHECK=true TestAxe5`: TOTAL 0.

Pending (maintainer), in addition to the slice 6 pending checks above:

1. Real browser at about 1280 CSS px (Chrome on Windows with display
   scaling): `/manifest/edit/4b4387f3-0755-5de4-a5a6-ffd36b4a40f5` shows
   the pager on one row and the grid directly under the buttons.
2. Keyboard-only pass of flash messages with a screen reader (NVDA or
   VoiceOver): the dashboard "Signed in as" notice is read as a status and
   the sign-in alert as an alert; on the grid editor a Lookup that changes
   nothing ("No fields changed", needs a lookup service) and Export: Tab
   reaches Close and returns to the button, Escape inside a cell editor
   closes the message and keeps the edit.
3. Deployments must now set `PRODUCTION_URL` (and optionally
   `MAILING_LIST_EMAIL` / `MAILING_LIST_SITE`, `MAILER_SENDER`,
   `SMTP_DOMAIN`).

Maintainer validation, slice 6 (2026-12-11): keyboard pass found a
squeezed pager pushing the grid down, flash messages not reachable by Tab
and unreliable Escape, and UVA addresses in the footer, banner links,
download links, mailing list and mail settings; all fixed in the slice 6
rework and rechecked (grid keyboard list, Lookup modal, flash Tab/Escape,
no virginia.edu on pages). Experimental /upload/bulk* dropped. Deferred:
lookup service keys (Q5), /cable through the gateway and import size
limits (Q1), multi-process cable, real S3 (go-live); port-80 and slice 8
system tests.
