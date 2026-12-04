# Uses Go on PATH, or the project-local toolchain in .toolchain/ if present.
GO := $(shell command -v go 2>/dev/null || echo $(CURDIR)/.toolchain/go/bin/go)
GOFMT := $(dir $(GO))gofmt
export GOPATH ?= $(if $(wildcard .toolchain/gopath),$(CURDIR)/.toolchain/gopath,$(shell $(GO) env GOPATH))

.PHONY: run dev build web seed askme test test-go test-web lint e2e verify docker clean

run: build ## one command: build everything and serve on :8080
	./bin/gridrc

build: web
	$(GO) build -o bin/gridrc ./cmd/server

web:
	cd web && npm ci --silent && npm run build && touch dist/.keep

dev: ## API on :8080 plus Vite dev server on :5173; stopping Vite stops the API too
	$(GO) build -o bin/gridrc-dev ./cmd/server
	./bin/gridrc-dev & pid=$$!; trap 'kill $$pid 2>/dev/null' EXIT INT TERM; cd web && npm run dev

askme: ## regenerate internal/askme/knowledge.md, the docs and code map AskMe answers from
	$(GO) run ./cmd/askmegen

seed: ## regenerate fixtures/seed/seed.v1.json and exports/ from the seed generator
	$(GO) run ./cmd/seedgen

test: test-go test-web

test-go:
	$(GO) vet ./...
	$(GO) test -race ./...
	$(GO) test -count=1 ./specs/
	$(GO) test -count=1 -run 'TestEditThenRecomputeThenReanalyse' ./internal/workspace/

lint: ## formatting and module hygiene, as CI checks them
	@test -z "$$($(GOFMT) -l cmd internal fixtures specs web/*.go)" || { $(GOFMT) -l cmd internal fixtures specs web/*.go; echo 'run gofmt -w'; exit 1; }
	$(GO) mod tidy -diff

test-web:
	cd web && npx tsc -b && npx vitest run

e2e: build
	cd web && npx playwright test

verify: test e2e

docker:
	docker build -t gridrc .

clean:
	rm -rf bin web/dist/assets data
