# Uses Go on PATH, or the project-local toolchain in .toolchain/ if present.
GO := $(shell command -v go 2>/dev/null || echo $(CURDIR)/.toolchain/go/bin/go)
export GOPATH ?= $(if $(wildcard .toolchain/gopath),$(CURDIR)/.toolchain/gopath,$(shell $(GO) env GOPATH))

.PHONY: run dev build web seed askme test test-go test-web e2e verify docker clean

run: build ## one command: build everything and serve on :8080
	./bin/gridrc

build: web
	$(GO) build -o bin/gridrc ./cmd/server

web:
	cd web && npm ci --silent && npm run build && touch dist/.keep

dev: ## API on :8080 plus Vite dev server on :5173
	$(GO) run ./cmd/server & cd web && npm run dev

askme: ## regenerate internal/askme/knowledge.md, the docs and code map AskMe answers from
	$(GO) run ./cmd/askmegen

seed: ## regenerate fixtures/seed/seed.v1.json and exports/ from the seed generator
	$(GO) run ./cmd/seedgen

test: test-go test-web

test-go:
	$(GO) vet ./...
	$(GO) test -race ./...

test-web:
	cd web && npx tsc -b && npx vitest run

e2e: build
	cd web && npx playwright test

verify: test e2e

docker:
	docker build -t gridrc .

clean:
	rm -rf bin web/dist/assets data
