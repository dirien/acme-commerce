# Acme Commerce: one entry point for humans, CI and coding agents.
# `make check` is the gate: generate, lint, test. It must pass before a PR.

UNIT     := pkg/httpx services/inventory services/orders
MODULES  := $(UNIT) test/e2e
SERVICES := inventory orders
GOLANGCI ?= golangci-lint
LINT     := $(GOLANGCI) run --config $(CURDIR)/.golangci.yml --build-tags=e2e ./...

.PHONY: check generate generate-check lint fmt test test-integration build up down hooks

check: generate-check lint test

generate:
	@for s in $(SERVICES); do (cd services/$$s && go generate ./...) || exit 1; done

# Fails when generated code is out of date with the OpenAPI specs in api/.
generate-check: generate
	@git diff --exit-code -- '*.gen.go' || (echo "generated code is stale: run 'make generate' and commit" && exit 1)

lint:
	@for m in $(MODULES); do echo "lint $$m"; (cd $$m && $(LINT)) || exit 1; done

fmt:
	@for m in $(MODULES); do (cd $$m && $(GOLANGCI) fmt --config $(CURDIR)/.golangci.yml ./...) || exit 1; done

test:
	@for m in $(UNIT); do (cd $$m && go test -race -count=1 ./...) || exit 1; done

# Starts both services with Docker Compose and runs the end-to-end tests.
test-integration:
	docker compose up --build --detach --wait
	cd test/e2e && go test -count=1 -tags=e2e ./... ; status=$$?; cd ../.. ; docker compose down ; exit $$status

build:
	@for s in $(SERVICES); do go build -o bin/$$s ./services/$$s || exit 1; done

up:
	docker compose up --build

down:
	docker compose down

hooks:
	git config core.hooksPath .githooks
