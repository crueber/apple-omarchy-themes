SHELL := /bin/bash
.DEFAULT_GOAL := help

VERSION ?= $(shell python3 -c 'import re; t=open("build/darwin/Info.plist").read(); m=re.search(r"<key>CFBundleShortVersionString</key>\s*<string>([^<]+)</string>", t); print(m.group(1) if m else "0.1.0")')
UNAME_S := $(shell uname -s)

.PHONY: help dev fmt fmt-check lint test test-slow bench build package dmg check product-check repo-check social-card site api mcp cli release publish

help: ## Show available targets
	@awk 'BEGIN {FS = ":.*## "}; /^[a-zA-Z0-9_-]+:.*## / {printf "  %-14s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

dev: ## Launch Omarchy Themes for Mac in Wails v3 dev mode
	wails3 dev -config ./build/config.yml

fmt: ## Format Go source files
	gofmt -w .

fmt-check: ## Verify Go formatting
	@unformatted=$$(gofmt -l .); \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted Go files:"; echo "$$unformatted"; exit 1; \
	fi

lint: ## Run Go vet and frontend JS syntax check + build
	cd frontend && npm run lint && npm run build
ifeq ($(UNAME_S),Darwin)
	go vet ./...
else
	go vet ./internal/catalog ./internal/palette ./internal/state ./internal/adapters ./internal/macos ./internal/version ./internal/updater
endif

test: ## Run Go unit tests with race detector
ifeq ($(UNAME_S),Darwin)
	go test -race ./...
else
	go test -race ./internal/catalog ./internal/palette ./internal/state ./internal/adapters ./internal/macos ./internal/version ./internal/updater
endif

test-slow: ## Run full test suite without cache
	$(MAKE) test GOFLAGS="-count=1"

bench: ## Run benchmarks
	go test -run='^$$' -bench=. ./internal/catalog ./internal/palette ./internal/state ./internal/adapters

build: ## Build native binary and frontend dist
	wails3 task build

package: ## Build & ad-hoc sign bin/omarchy-themes-for-mac.app
	wails3 task package

dmg: release ## Build Universal macOS DMG, ZIP, and SHA256SUMS

social-card: ## Render social preview cards (1200x630 and 1280x640)
	@bash scripts/render-social-card.sh

site: ## Stage static marketing site into dist/site
	@bash scripts/site-stage.sh dist/site

repo-check: ## Verify repository baseline files, workflows, and hygiene
	@bash scripts/check-repo.sh

product-check: ## Verify static marketing site against PRODUCT-CHECKLIST.md
	@bash scripts/check-product.sh

check: fmt-check lint test repo-check product-check ## Run full local & CI quality gate

api: ## Not applicable (local desktop app — see ADR 0001)
	@echo "N/A: Omarchy Themes for Mac is a local desktop utility without a remote API."

mcp: ## Not applicable (local desktop app — see ADR 0001)
	@echo "N/A: Omarchy Themes for Mac is a local desktop utility without an MCP server."

cli: ## Not applicable (local desktop app — see ADR 0001)
	@echo "N/A: Omarchy Themes for Mac is a local desktop utility (supports --background flag)."

release: ## Build Universal macOS self-signed release artifacts in dist/
	@VERSION="$(VERSION)" bash scripts/make-dmg.sh

publish: ## Dispatch Forgejo -> GitHub mirror workflow
	tea api -X POST /repos/crueber/apple-omarchy-themes/actions/workflows/publish-github.yml/dispatches --login git.packden.us -d '{"ref":"main","inputs":{"ref":"main","bump":"none"}}'
