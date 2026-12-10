GO ?= go
LINTER ?= golangci-lint
TEMPL ?= templ
SERVICE ?= emma
REPO_ROOT := $(abspath $(dir $(lastword $(MAKEFILE_LIST)))/..)

.PHONY: all format build build-index test lint lint-fix templ sqlc assets locales migrate run migrate-index run-index create-admin

all: build test format lint

format:
	$(GO) fmt ./...

build:
	$(GO) build -o $(SERVICE) ./cmd/emma

build-index:
	$(GO) build -o emma-index ./cmd/emma-index

test:
	$(GO) test ./...

lint:
	$(LINTER) run

lint-fix:
	$(LINTER) run --fix

# Regenerate the committed *_templ.go files.
templ:
	$(TEMPL) generate

SQLC ?= sqlc

# Regenerate the committed sqlc query code (internal/data/dbgen).
sqlc:
	$(SQLC) generate

# Create the first administrator: make create-admin EMAIL=you@example.org
# (password from EMMA_ADMIN_PASSWORD or typed on stdin).
create-admin:
	$(GO) run ./cmd/emma create-admin --email "$(EMAIL)"

# Refresh the static copies of the Rails compiled assets and public/ files.
assets:
	rm -rf static/assets static/public
	mkdir -p static/assets static/public
	cp -r $(REPO_ROOT)/app/assets/builds/. static/assets/
	rm -f static/assets/.keep
	cp -r $(REPO_ROOT)/app/assets/images/. static/assets/
	cp -r $(REPO_ROOT)/public/. static/public/
	cp -r static/extra/. static/assets/

# Refresh the verbatim copy of config/locales.
locales:
	find locales -name '*.yml' -delete
	cp -r $(REPO_ROOT)/config/locales/. locales/

migrate:
	MIGRATIONS_DIR=migrations $(GO) run ./cmd/emma migrate

run:
	DEPLOYMENT=local $(GO) run ./cmd/emma

# emma-index (EMMA Unified Index): migrations go to the "index" schema.
migrate-index:
	MIGRATIONS_DIR=index-migrations $(GO) run ./cmd/emma-index migrate

run-index:
	DEPLOYMENT=local $(GO) run ./cmd/emma-index
