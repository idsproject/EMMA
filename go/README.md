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
