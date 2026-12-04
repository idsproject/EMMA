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
