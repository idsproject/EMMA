# EMMA Rails-to-Go translation progress

Slice order (transformation-definition section 7): 1, 1a, 2, 3, 4, 5, 6, 7, 8.
Only a maintainer changes a status to `done`, after running the pending
checks listed for that slice.

| Slice | Name | Status |
|---|---|---|
| 1 | Foundation | done |
| 1a | EMMA Unified Index | done |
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
