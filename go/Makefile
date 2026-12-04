GO ?= go
LINTER ?= golangci-lint
TEMPL ?= templ
SERVICE ?= emma
REPO_ROOT := $(abspath $(dir $(lastword $(MAKEFILE_LIST)))/..)

.PHONY: all format build test lint lint-fix templ assets locales migrate run

all: build test format lint

format:
	$(GO) fmt ./...

build:
	$(GO) build -o $(SERVICE) ./cmd/emma

test:
	$(GO) test ./...

lint:
	$(LINTER) run

lint-fix:
	$(LINTER) run --fix

# Regenerate the committed *_templ.go files.
templ:
	$(TEMPL) generate

# Refresh the static copies of the Rails compiled assets and public/ files.
assets:
	rm -rf static/assets static/public
	mkdir -p static/assets static/public
	cp -r $(REPO_ROOT)/app/assets/builds/. static/assets/
	rm -f static/assets/.keep
	cp -r $(REPO_ROOT)/app/assets/images/. static/assets/
	cp -r $(REPO_ROOT)/public/. static/public/

# Refresh the verbatim copy of config/locales.
locales:
	find locales -name '*.yml' -delete
	cp -r $(REPO_ROOT)/config/locales/. locales/

migrate:
	MIGRATIONS_DIR=migrations $(GO) run ./cmd/emma migrate

run:
	DEPLOYMENT=local $(GO) run ./cmd/emma
