.PHONY: dev build check check-comments check-fast check-all test lint vet gofmt golangci vuln \
        test-go test-pg test-e2e test-frontend lint-frontend check-frontend golangci-pg vet-windows setup \
        release-check screenshots help

# VERSION feeds `blunderdb version`'s app-version line (internal/cli.appVersion,
# see internal/cli/version.go). It tracks the nearest git tag, same as CI
# (.github/workflows/build.yml); "dev" if there is no tag/repo (e.g. a source
# tarball build).
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

# engine/neural and engine/board sweep whole kernels and move lists in their
# tests: fine natively, but the race detector's slowdown pushes them past any
# sane timeout, so they run on their own without -race — the same split as the
# CI `test` job.
KERNELS := ./pkg/blunderdb/engine/neural/ ./pkg/blunderdb/engine/board/
GO_PKGS_RACE = $(shell go list ./... | grep -v -E '/pkg/blunderdb/engine/(neural|board)$$' | grep -v node_modules)

# Tracked Go files gofmt itself has an opinion on (skip the generated
# frontend/wailsjs and the frontend/dist stub — neither is Go anyway, but
# both can appear under a naive find).
GOFMT_FILES = $(shell git ls-files '*.go' | grep -v '^frontend/')

dev:
	wails dev -tags webkit2_41

build:
	wails build -trimpath -tags webkit2_41 -ldflags "-X github.com/kevung/blunderdb/internal/cli.appVersion=$(VERSION)"

# main.go embeds frontend/dist; a checkout that never built the frontend has
# no such directory and every Go command dies on the embed pattern. A stub is
# enough for the backend targets (CI does the same).
frontend/dist:
	mkdir -p $@ && touch $@/.gitkeep

# check-fast is what .githooks/pre-commit runs on every commit: seconds, no
# network, no Docker — gofmt, `go vet`, and the frontend's own fast gates
# (eslint, prettier --check). Everything that needs a full test run
# (test-go, golangci, govulncheck, PG, e2e) waits for `check`/`check-all`.
check-fast: gofmt vet lint-frontend

# check is the local pre-push loop: the cheap checks of CI's build.yml `test`
# and `lint` jobs — go vet (linux and GOOS=windows), golangci-lint (default and
# `postgres` build tag), govulncheck, Go and frontend tests, eslint/prettier and
# the two svelte gates (warnings budget, svelte-check type budget).
# Left to CI alone: the multi-OS matrix (macOS arm64 kernel identity, Windows
# tests), the Docker jobs (test-pg, hostile-smoke, serve image), Playwright,
# coverage and benchmark reporting, fuzzing and the nightly schedule.
# `golangci` here does not need a separate gofmt pass: .golangci.yml enables
# the gofmt/goimports formatters, so `golangci-lint run` already catches what
# check-fast's `gofmt` target catches (plus goimports' import-grouping).
check: vet vet-windows golangci golangci-pg check-comments vuln test-go test-frontend lint-frontend check-frontend

# check-all is full CI parity: check, plus the PostgreSQL contract suite
# (needs Docker — see test-pg, which says so loudly if it isn't there), the
# Playwright end-to-end suite (needs a browser), and the release
# version-string check. golangci-lint's second pass with
check-all: check test-pg test-e2e release-check

test: test-go test-frontend

lint: vet golangci lint-frontend

vet: frontend/dist
	go vet ./...

# gofmt -l lists files gofmt disagrees with; a non-empty list is a failure.
# Kept as its own target even though `golangci` also catches this (via the
# gofmt formatter enabled in .golangci.yml), because check-fast must not pay
# for a full golangci-lint run on every commit.
gofmt:
	@bad="$$(gofmt -l $(GOFMT_FILES))"; \
	if [ -n "$$bad" ]; then \
		echo "gofmt: the following files are not gofmt-clean:" >&2; \
		echo "$$bad" >&2; \
		echo "run: gofmt -w $$bad" >&2; \
		exit 1; \
	fi

test-go: frontend/dist
	go test -race -count=1 $(GO_PKGS_RACE)
	go test -count=1 $(KERNELS)

# test-pg replays the storage contract and the migrate package against a real
# PostgreSQL via testcontainers (pkg/blunderdb/storage/postgres/postgres_test.go)
# — the same command and BLUNDERDB_REQUIRE_PG=1 env var as CI's test-postgres
# job (.github/workflows/build.yml), so a missing or broken Docker daemon
# fails loudly here too instead of the suite silently skipping itself (the
# skip/fatal split is in postgres_test.go). storage/postgres alone runs about
# 1100 s on a laptop under Docker, past go test's default 900 s and close to
# CI's 1200 s, hence 1800 s here; CI splits the package in shards instead.
test-pg: frontend/dist
	BLUNDERDB_REQUIRE_PG=1 go test -tags postgres -timeout 1800s -count=1 \
		./pkg/blunderdb/storage/postgres/... ./pkg/blunderdb/migrate/...

# test-e2e is the Playwright suite (frontend/tests/e2e): it drives a real
# browser against the built app, so it stays out of `check` and only runs as
# part of check-all/CI.
test-e2e:
	cd frontend && npm run test:e2e

# screenshots regenerates the documentation gallery — doc/source/_static/screenshot.png
# (README/index hero shot) and doc/source/img/panel_*.png (manuel.rst,
# guide_utilisateur.rst) — from the real UI on a mocked Wails backend, on the
# same showcase dataset (frontend/tests/e2e/helpers/showcase.js). Writes
# tracked files: not part of check/check-all, run on demand and verified at
# release time (skill release-blunderdb). BLUNDERDB_E2E_PORT picks a free
# port if 5173 is already in use.
screenshots:
	cd frontend && SCREENSHOT=1 npx playwright test screenshot

# help regenerates the in-app help bundles (frontend/public/help/*.bin, gzip-compressed JSON) from
# the documentation they duplicate — doc/source/raccourcis.rst, cmd_mode.rst and
# the eight gettext catalogues — plus the hand-written prose fragments under
# frontend/src/i18n/help/prose/. Writes tracked files: not part of check, but
# TestHelpBundlesAreCurrent (go test ./cmd/help-gen) fails when they are stale,
# so a documentation change that forgets this target stops the build.
help:
	go run ./cmd/help-gen

golangci: frontend/dist
	golangci-lint run ./...

# The default pass never sees the files behind the `postgres` build tag.
golangci-pg: frontend/dist
	golangci-lint run --build-tags postgres ./...

# Catches Unix-only calls that compile here and break the Windows build.
vet-windows: frontend/dist
	GOOS=windows go vet ./...

# The two Svelte gates CI runs after lint: compiler-warnings budget and the
# svelte-check type budget (ceilings in frontend/.svelte-*-budget).
check-frontend:
	cd frontend && npm run check:svelte-warnings && npm run check:types

# setup wires the versioned git hooks (.githooks/pre-commit) into this clone.
setup:
	git config core.hooksPath .githooks

vuln: frontend/dist
	govulncheck ./...

check-comments:
	scripts/check-comments.sh

lint-frontend:
	cd frontend && npm run lint && npm run format:check

test-frontend:
	cd frontend && npm test

# The three version strings (doc/source/conf.py, frontend metaStore.js,
# wails.json) must agree; scripts/release.sh --check exits non-zero if not.
release-check:
	scripts/release.sh --check

# Le front web (#295, ADR-0039). Le résultat est VERSIONNÉ dans
# internal/server/webui/dist et embarqué dans le binaire : un binaire bâti
# depuis une étiquette doit contenir la page que cette étiquette décrit, et
# `go build ./cmd/serve` sur une machine sans Node doit produire un démon qui
# marche. À relancer quand frontend/src/web/ change — rien ne détecte un dist
# périmé, et l'ADR-0039 le dit en toutes lettres.
.PHONY: web
web:
	cd frontend && npm run build:web

# Le noyau WebAssembly SIMD des réseaux de vision. Le module est VERSIONNÉ dans
# frontend/src/vision/nets/winograd.wasm.js : le build habituel l'embarque avec
# le reste du front, sans compilateur C. À relancer (emcc, Emscripten) quand
# winograd.c change ; vision.nets.fidelity.test.js échoue tant qu'il est périmé.
.PHONY: vision-wasm
vision-wasm:
	frontend/scripts/build-winograd-wasm.sh
