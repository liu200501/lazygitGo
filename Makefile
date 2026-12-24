# Shortcuts for developing on macOS and Linux. `make` alone runs the app.

GO ?= go

.DEFAULT_GOAL := dev
.PHONY: dev build test full-test fmt vet check clean clean-cache size help

dev: ## Run the app with live reload (the default)
	$(GO) tool mygo dev

build: ## Build the app into build/
	APP_VERSION="$$(bash scripts/version.sh)" bash scripts/sync-version.sh
	APP_VERSION="$$(bash scripts/version.sh)" $(GO) tool mygo build

test: ## Test what has uncommitted changes, or: make test PKG=./internal/app RUN=Theme
	@pkgs="$(PKG)"; \
	if [ -z "$$pkgs" ]; then \
		pkgs=$$({ git diff --name-only HEAD; git ls-files --others --exclude-standard; } | grep '\.go$$' \
			| while read -r f; do d=$$(dirname "$$f"); if [ -d "$$d" ]; then echo "./$$d"; fi; done | sort -u); \
	fi; \
	if [ -z "$$pkgs" ]; then echo "No changed Go packages. Use make full-test, or set PKG."; exit 0; fi; \
	set -x; CGO_ENABLED=0 $(GO) test -count=1 -timeout=10m $(if $(RUN),-run '$(RUN)') $$pkgs

full-test: ## Test every package (slow)
	CGO_ENABLED=0 GOWORK=off $(GO) test -count=1 -timeout=10m ./...

fmt: ## Format the Go sources
	gofmt -w cmd internal

vet: ## Vet Go and the UI code
	$(GO) tool mygo vet .

check: ## Fail on unformatted files, then vet (run before a pull request)
	@files="$$(gofmt -l cmd internal)"; if [ -n "$$files" ]; then echo "Not formatted:"; echo "$$files"; exit 1; fi
	$(GO) tool mygo vet .

clean: ## Remove build output and cached test results of this project
	rm -rf ./build ./.mygo
	rm -f ./mygo_windows_*.syso
	$(GO) clean -testcache

clean-cache: clean ## Also empty the Go build cache, which all Go projects share
	$(GO) clean -cache

size: ## Show how much disk the build output and the Go build cache take
	@du -sh build .mygo "$$($(GO) env GOCACHE)" 2>/dev/null || true

help: ## List these commands
	@grep -hE '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F ':.*## ' '{printf "  make %-12s %s\n", $$1, $$2}'
