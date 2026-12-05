# The only entry point for build, check, test and deploy. `make help` lists targets.

SHELL := /bin/bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := help

TOOL      := go tool -modfile=tools/go.mod
VERSION   ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT    ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
LDFLAGS   := -s -w -X git.juzo.io/juzo/hashi/internal/app.Version=$(VERSION) -X git.juzo.io/juzo/hashi/internal/app.Commit=$(COMMIT)$(if $(filter v%,$(VERSION)), -X git.juzo.io/juzo/hashi/internal/pulse.ReleaseTag=$(VERSION),)

.PHONY: chromium-install web-lint web-types web-test help-text-summary check-go check-go-ci check-web scan scan-go scan-web pulse-sign pulse-sleeper pulse-image-size pulse-size pulse-dist test-race test-integration test-e2e contract-capture contract-drift deploy-test build-config-check help image deploy rollback smoke check fmt-check lint test generate generate-check web-install web-check help-text build-web build dev clean

help: ## list targets
	@awk 'BEGIN{FS=":.*## "} /^[a-z-]+:.*## /{printf "  %-18s %s\n",$$1,$$2}' $(MAKEFILE_LIST)

check: check-go check-web ## fast local verification (cached Go tests without -race + web checks)

check-go: fmt-check build-config-check deploy-test lint test ## local Go checks (fast, cached, non-race)

check-go-ci: fmt-check build-config-check deploy-test lint test-race pulse-size ## CI Go checks (full -race + Pulse size)

check-web: web-check generate-check ## web lint, types, unit tests, and generated-code freshness

fmt-check: ## fail if any Go file is not gofmt-ed
	@out="$$(gofmt -l $$(git ls-files -co --exclude-standard '*.go'))"; \
	  if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

lint: ## golangci-lint (includes govet, pinned in tools/go.mod) + the agent installer
	shellcheck internal/pulse/install.sh
	$(TOOL) golangci-lint run ./...

test: ## fast cached unit + contract tests (local default; CI runs test-race)
	go test ./...

test-race: ## unit + contract tests with Go's race detector (CI and explicit local check)
	@if [ -n "$${CI_GO_PATHS:-}" ]; then \
	  python3 tools/ci/go-test.py; \
	else \
	  go test -race -count=1 -timeout=15m ./...; \
	fi

generate: ## regenerate sqlc and OpenAPI code
	@if [ -f sqlc.yaml ]; then $(TOOL) sqlc generate; fi
	$(TOOL) oapi-codegen -config internal/httpapi/gen/oapi.yaml api/openapi.yaml
	go run ./internal/httpapi/scopegen api/openapi.yaml internal/httpapi/gen/scopes.gen.go
	cd web && pnpm run --silent generate:api

GENERATED := $(wildcard internal/store/db internal/httpapi/gen/server.gen.go internal/httpapi/gen/scopes.gen.go web/src/lib/api/schema.gen.ts)

generate-check: web-install ## fail if generated code is stale (compares checksums before/after regenerating)
	@[ -n "$(GENERATED)" ] || exit 0; \
	  before="$$(find $(GENERATED) -type f -print0 | sort -z | xargs -0 cksum | cksum)"; \
	  $(MAKE) --no-print-directory generate >/dev/null; \
	  after="$$(find $(GENERATED) -type f -print0 | sort -z | xargs -0 cksum | cksum)"; \
	  if [ "$$before" != "$$after" ]; then echo "generated code was stale: regenerated, review and commit it"; exit 1; fi

deploy-test: ## deploy.sh bookkeeping against stubbed ssh/pct/docker
	deploy/test/rollback_test.sh

build-config-check: ## Dockerfile cross-compiles on $$BUILDPLATFORM; release keeps amd64+arm64 (11-delivery §6.2)
	@f=deploy/docker/Dockerfile; w=.gitea/workflows/release.yml; ok=1; \
	  [ "$$(grep -c -- '--platform=$$BUILDPLATFORM' $$f)" -ge 2 ] || { echo "$$f: build stages must use --platform=\$$BUILDPLATFORM"; ok=0; }; \
	  grep -q 'GOARCH=$$TARGETARCH' $$f || { echo "$$f: go build must cross-compile with GOARCH=\$$TARGETARCH"; ok=0; }; \
	  grep -q 'platforms: linux/amd64,linux/arm64' $$w || { echo "$$w: must build linux/amd64,linux/arm64"; ok=0; }; \
	  [ $$ok = 1 ]

web-install:
	cd web && pnpm install --frozen-lockfile --silent

web-check: web-lint web-types web-test help-text-summary ## prettier + eslint + svelte-check + vitest, and the help-text report

web-lint: web-install
	cd web && pnpm run --silent lint

web-types: web-install
	cd web && pnpm run --silent check

web-test: web-install
	cd web && pnpm run --silent test

help-text-summary: web-install
	@cd web && node scripts/help-text.mjs

chromium-install: web-install
	cd web && pnpm exec playwright install --with-deps chromium

help-text: ## every help sentence in the admin UI, by file (10c §4)
	@cd web && node scripts/help-text.mjs --files --text

build-web: web-install ## build the SPA into internal/web/dist (embedded by go build)
	cd web && pnpm run --silent build
	touch internal/web/dist/.gitkeep # the adapter empties dist; go:embed needs the dir in fresh checkouts

build: build-web ## build bin/hashi (with the SPA) for this machine
	CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)' -o bin/hashi ./cmd/hashi

scan: scan-go scan-web ## known vulnerabilities: govulncheck (Go) and pnpm audit of shipped web packages (threat model §7)

scan-go:
	$(TOOL) govulncheck ./...

scan-web: web-install
	cd web && pnpm audit --prod

test-integration: ## real sshd, Traefik and Pebble in Docker containers (-tags integration)
	go test -tags integration -count=1 -run 'Real|Integration' ./...

test-e2e: build-web ## Playwright against a real -tags dev binary (virtual passkey authenticator)
	CGO_ENABLED=0 go build -tags dev -o bin/hashi-e2e ./cmd/hashi
	cd web && pnpm exec playwright test

ENV ?= prod
TAG ?= $(COMMIT)

image: ## build the multi-arch image locally (no push)
	docker buildx build --platform linux/amd64,linux/arm64 -f deploy/docker/Dockerfile \
	  --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) -t hashi:$(COMMIT) .

deploy: ## deploy TAG (default: short SHA of HEAD) to ENV (deploy/targets/$(ENV).env)
	deploy/deploy.sh deploy $(ENV) $(TAG)

rollback: ## return ENV to the tag that was running before the last deploy
	deploy/deploy.sh rollback $(ENV)

smoke: ## readyz, version, SPA and public listeners on ENV
	deploy/deploy.sh smoke $(ENV) $(if $(filter command line,$(origin TAG)),$(TAG),)

pulse-dist: ## Pulse binaries and SHA-256 checksums in dist/pulse (VERSION=...)
	mkdir -p dist/pulse
	for a in amd64 arm64; do \
		CGO_ENABLED=0 GOOS=linux GOARCH=$$a go build -trimpath -ldflags "-s -w -X main.Version=$(or $(VERSION),dev)" -o dist/pulse/hashi-pulse-$$a ./agents/pulse; \
		(cd dist/pulse && sha256sum hashi-pulse-$$a | cut -d' ' -f1 > hashi-pulse-$$a.sha256); \
	done

pulse-sign: ## sign dist/pulse with $$PULSE_SIGNING_KEY and $$PULSE_SIGNING_KEY_MLDSA (VERSION=...), as the release job does
	go run ./cmd/pulsesign sign dist/pulse $(VERSION)
	go run ./cmd/pulsesign verify dist/pulse $(VERSION) agents/pulse/signing_key.go
	# Agents up to v1.2.0 update from hashi-pulse-linux-<arch>: publish copies under that name until every agent runs a
	# later release (the signature covers version, arch and checksum, not the file name).
	for a in amd64 arm64; do for s in '' .sha256 .sig .mldsa.sig; do cp dist/pulse/hashi-pulse-$$a$$s dist/pulse/hashi-pulse-linux-$$a$$s; done; done

pulse-sleeper: ## rebuild the committed sleeper binaries from their source (needs Docker)
	agents/pulse/sleeper/build.sh

pulse-size: pulse-dist ## the agent stays under 10 MB compressed (08 §1)
	for a in amd64 arm64; do n=$$(gzip -c dist/pulse/hashi-pulse-$$a | wc -c); echo "agent $$a: $$n bytes"; [ $$n -lt 10000000 ]; done

pulse-image-size: ## the agent image stays under 10 MB compressed (08 §1)
	docker build -q -f deploy/docker/Pulse.Dockerfile -t hashi-pulse:size-check .
	n=$$(docker save hashi-pulse:size-check | gzip -c | wc -c); echo "agent image: $$n bytes"; [ $$n -lt 10000000 ]

contract-capture: ## record read-only responses from PROVIDER (hetzner) into .contracts-raw/, then sanitize into testdata/contracts/
	@test "$(PROVIDER)" = hetzner || { echo "PROVIDER=hetzner is the only one so far"; exit 2; }
	python3 -I tools/contract-capture/hetzner.py
	python3 -I tools/contract-capture/sanitize.py .contracts-raw/hetzner testdata/contracts/hetzner testdata/contracts/denylist.txt

contract-drift: ## re-run the read-only Hetzner capture and diff response shapes against testdata/contracts (CI: weekly)
	python3 -I tools/contract-capture/hetzner.py
	python3 -I tools/contract-capture/shape_diff.py .contracts-raw/hetzner testdata/contracts/hetzner

dev: web-install ## dev build (-tags dev) on :8080 with ./data + Vite on :5173; passkeys work on http://localhost:5173
	@mkdir -p data && [ -s data/dev-master.key ] || go run ./cmd/hashi keygen > data/dev-master.key
	@trap 'kill 0' EXIT; \
	  HASHI_MASTER_KEY_FILE=data/dev-master.key HASHI_DEV_WEBAUTHN_ORIGIN=http://localhost:5173 HASHI_DEV_DNS_FIXTURES=testdata/contracts/hetzner \
	  go run -tags dev ./cmd/hashi -data-dir ./data -admin-addr 127.0.0.1:8080 -public-apps-addr off -public-status-addr off & \
	  cd web && pnpm run dev

clean:
	rm -rf bin dist web/.svelte-kit
	find internal/web/dist -mindepth 1 ! -name .gitkeep -delete
