# EMMA (Go)

Go translation of the EMMA Rails application, deployed behind the IDS gateway.
Progress per slice: [TRANSLATION_PROGRESS.md](TRANSLATION_PROGRESS.md).

```sh
make build test            # build ./emma, run tests (DB tests need DB_URL)
make migrate               # apply migrations/ to DB_URL (go_schema_migrations)
DEPLOYMENT=local DB_URL=postgres://... SERVERPORT=8080 ./emma
make templ                 # regenerate committed *_templ.go files
make assets locales        # refresh copies of Rails assets/public and locales
```

Outside `DEPLOYMENT=local` the service refuses to start without
`GATEWAY_SHARED_SECRET`.

## Accounts and sign-in

EMMA launches with local accounts only. Create the first administrator,
who then creates the other accounts under `/account`:

```sh
EMMA_ADMIN_PASSWORD=... DB_URL=postgres://... ./emma create-admin --email admin@example.org
```

- `SECRET_KEY_BASE` keys the remember-me cookie and password reset tokens
  (a per-process key is used, with a warning, when unset).
- Password reset email goes through `SMTP_DOMAIN`/`SMTP_PORT` from
  `MAILER_SENDER` (default `CONTACT_EMAIL`); with `DEPLOYMENT=local` it is
  only logged. The UVA defaults in `env_var.en.yml` for these two are not
  used: without `SMTP_DOMAIN` no mail is sent.
- No UVA address or host is shown: the footer contact is `CONTACT_EMAIL`;
  `PRODUCTION_URL` (deployment notice link, enrollment link, retrieval
  links of new submissions) must be set outside `DEPLOYMENT=local`, where
  it defaults to `http://localhost:$SERVERPORT`; the enrollment pages
  mention a mailing list only when `MAILING_LIST_EMAIL` (and optionally
  `MAILING_LIST_SITE`) is set.
- Campus sign-in (OpenID Connect) is off unless `OIDC_ENABLED=true`
  with `OIDC_ISSUER_URL`, `OIDC_CLIENT_ID` and `OIDC_CLIENT_SECRET`
  (redirect URI `<site>/users/auth/oidc/callback`).
- `EMMA_TEST_SIGN_IN=true` (local only) enables `/users/sign_in_as` for
  the Rails system tests.
- `make sqlc` regenerates `internal/data/dbgen` from `internal/data/queries`.

## emma-index

`cmd/emma-index` is the EMMA Unified Index (Search API `GET /search`, Ingest
API `PUT /records`, `POST /recordDeletes`, `POST /recordGets`), replacing the
search/ingest services UVA ran. It stores records in the `index` schema
(PostgreSQL full-text search) and keeps its migration versions in
`index.go_schema_migrations`.

```sh
make build-index
make migrate-index                                   # DB_URL; search_path forced to "index"
DEPLOYMENT=local INGEST_API_KEY=... DB_URL=... SERVERPORT=8082 ./emma-index
```

The Ingest API requires `X-API-Key: $INGEST_API_KEY`; emma-index refuses to
start without `INGEST_API_KEY`, and outside `DEPLOYMENT=local` without
`GATEWAY_SHARED_SECRET`. Point the Rails app at it with
`SERVICE_SEARCH_{PRODUCTION,STAGING,TEST}` and
`SERVICE_INGEST_{PRODUCTION,STAGING,TEST}` (and the same `INGEST_API_KEY`);
`testdata/contract/index_contract.rb` checks the Rails clients against it.

## Search (slice 4)

The EMMA service calls the emma-index Search API server to server:

| Variable | Use |
|---|---|
| `EMMA_INDEX_URL` | emma-index base URL (the only search engine; the `engine` URL parameter is ignored) |
| `INGEST_API_KEY` | sent as `X-API-Key` |
| `GATEWAY_SHARED_SECRET` | sent as `X-Gateway-Auth` |
| `IA_ENABLED`, `ACE_ENABLED`, `BV_ENABLED` | partner records, filters and links (hidden when off) |
| `SEARCH_SAVE_SEARCHES` | `true` records each search in `search_calls` (default off; see TRANSLATION_PROGRESS) |

Seed a local emma-index with the 338 parity records
(`testdata/golden/4/index_seed.json`, built by
`testdata/contract/make_index_seed.rb`):

```sh
INDEX_URL=http://localhost:8082 INGEST_API_KEY=... testdata/contract/seed_index.sh
```

## Uploads and storage (slice 5)

Submissions (`/upload/*`) store their files Shrine-compatibly (the
`uploads.file_data` JSON is unchanged) in a cache area while the entry form
is open and in the store once the entry is submitted; completed entries are
sent to emma-index (`PUT /records`, removals `POST /recordDeletes`).

| Variable | Use |
|---|---|
| `SHRINE_CLOUD_STORAGE` | `true` selects S3 on a local instance; staging and production always use S3 |
| `SHRINE_STORAGE_DIR` | file system storage root (local, default `storage`): `upload/` and `upload_cache/` |
| `AWS_BUCKET`, `AWS_REGION` | S3 bucket and region; required (start-up refusal) unless `DEPLOYMENT=local` |
| `AWS_ACCESS_KEY_ID`, `AWS_SECRET_KEY` | static S3 keys; without them the default AWS credential chain (IAM role) applies |
| `UPLOAD_MAX_SIZE` | largest accepted file in bytes (Go only; default 1 GiB; larger uploads get 413) |
| `FILE_UPLOAD_MIN_SIZE`, `STRICT_FORMATS` | file validation, as in Rails |
| `DOWNLOAD_EXPIRATION` | lifetime (seconds) of the presigned S3 URL `/download/:id` redirects to |
| `INGEST_MAX_SIZE`, `REINDEX_BATCH_SIZE`, `DISABLE_UPLOAD_INDEX_UPDATE` | Ingest API batching / off switch |
| `UPLOAD_FORCE_DELETE`, `UPLOAD_EMERGENCY_DELETE`, `UPLOAD_TRUNCATE_DELETE`, `UPLOAD_DEV_TITLE_PREFIX` | UploadWorkflow options |

S3 objects are written without public ACLs under `upload/` and
`upload_cache/` (`rwl_` prefixed when not deployed) and are only served
through `GET /download/:id`, which checks sign-in and authorization first.
File system storage files are streamed by the same route.

## Manifests and bulk submission (slice 6)

Bulk manifests (`/manifest/*`, `/manifest_item/*`) are edited in the grid
editor and submitted from `/manifest/remit/:id`. The browser talks to the
ActionCable endpoint `GET /cable` (WebSocket, `actioncable-v1-json`; the
session identifies the user, the Origin must be allowed or the request's
own origin). Lookups and submissions run as River jobs (`LookupJob` in the
`normal` queue, `SubmitJob` in `submit_normal`, 3 attempts, retry-safe);
their messages go only to the subscriptions of the user who started them,
and job results (`/manifest/get_job_result/:job_id`,
`/tool/get_job_result/:job_id`) only to that user. Several EMMA processes
share broadcasts through PostgreSQL `LISTEN/NOTIFY` (channel
`emma_cable`).

| Variable | Use |
|---|---|
| `WORLDCAT_ENABLED`, `GOOGLE_ENABLED`, `CROSSREF_ENABLED` | bibliographic lookup services (default false; with none enabled no Lookup button is shown). TODO(Q5) |
| `WORLDCAT_API_KEY`, `GOOGLE_API_KEY`, `CROSSREF_API_KEY` | their API keys |
| `MANIFEST_IMPORT_MAX_SIZE` | largest CSV/JSON import body in bytes (Go only; default 10485760; larger gets 413) |
| `MANIFEST_IMPORT_MAX_ROWS` | most rows per import (Go only; default 1000; more gets 422; bad rows are reported as "Row N: ...") |
| `DEBUG_CABLE`, `DEBUG_JOB` | debug logging of cable frames and jobs |

Imports read only the posted file contents; nothing is fetched from a URL
or a server path. The Tyk gateway must pass WebSocket upgrades on `/cable`
(TODO(Q1)).

## Layout reflow check

`internal/views/layout/layout.css` (emitted after `application.css`) holds
the Go layout fixes for 200%/400% zoom and the scroll-to-top button gutter.
`testdata/contract/reflow_check.js` checks the slice 1-5 pages for header
overlap, the account controls leaving the upper right of the logo row, the scroll button covering content or the focused element, and
horizontal page scrolling at 1280x1024 (100%), 960x540 and 640x512 (200%) and
320x256 (400%):

```sh
REFLOW_CHECK=true DB_URL=postgres://... CHROMEDRIVER=/path/to/chromedriver \
NODE_PATH=/path/to/node_modules go test ./app -run TestReflow -timeout 40m
```
