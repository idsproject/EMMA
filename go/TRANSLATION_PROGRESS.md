# EMMA Rails-to-Go translation progress

Slice order (transformation-definition section 7): 1, 1a, 2, 3, 4, 5, 6, 7, 8.
Only a maintainer changes a status to `done`, after running the pending
checks listed for that slice.

| Slice | Name | Status |
|---|---|---|
| 1 | Foundation | done |
| 1a | EMMA Unified Index | done |
| 2 | Auth | done |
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

---

## Slice 1a: EMMA Unified Index

- **Status:** built, validation pending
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

- **Status:** built, validation pending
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
