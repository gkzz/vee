.DEFAULT_GOAL := help

MISE := mise
# Keep setup scoped to the docs tools even when mise loads user tools.
DOCS_TOOLS := node pnpm go
TASKS := docs-lint versions

.PHONY: help install install-apply install-docs-apply install-go-apply tasks docs-ready docs-deps-ready $(TASKS)

help:
	@printf '%s\n' \
	  'make install             Preview locked tool and dependency installation' \
	  'make install-apply       Install locked tools and dependencies' \
	  'make install-docs-apply  Install locked documentation tools and dependencies' \
	  'make install-go-apply    Install locked Go and download Go modules' \
	  'make release-pr SEMVER=patch  Open a PR locally from remote main (patch, minor or major). Merging approves publication.' \
	  'make bench-custom        Sample offline custom manager costs (GNU time)' \
	  'make test-release        Run offline release tests' \
	  'make smoke-test-native   Smoke-test a local build for this OS and architecture' \
	  'make smoke-test-archives Build six archives and smoke-test Linux amd64' \
	  'make tasks               List available mise tasks' \
	  'make versions            Show documentation tool versions' \
	  'make docs-lint           Check English, diagnostic codes, links and Mermaid syntax'

.PHONY: test-release release-pr
test-release:
	bash utils/release/test-release.sh

release-pr:
	bash utils/release/release-pr.sh

.PHONY: smoke-test-native smoke-test-archives
smoke-test-native:
	go run -buildvcs=false -mod=readonly ./utils/release/smoke

smoke-test-archives:
	bash utils/release/smoke-test-archives.sh

install:
	$(MISE) install --locked --dry-run $(DOCS_TOOLS)
	$(MISE) run --dry-run --skip-tools install-docs-deps

install-apply: install-docs-apply

install-docs-apply:
	$(MISE) install --locked $(DOCS_TOOLS)
	$(MISE) run install-docs-deps

install-go-apply:
	$(MISE) install --locked go
	$(MISE) exec go -- go mod download

tasks:
	$(MISE) tasks

docs-ready:
	@set -e; for tool in $(DOCS_TOOLS); do \
	  expected=$$($(MISE) config get --file .config/mise/config.toml "tools.$$tool"); \
	  if ! actual=$$($(MISE) which --version "$$tool"); then \
	    printf 'Cannot resolve %s %s. Run make install-docs-apply to install the locked tools.\n' "$$tool" "$$expected" >&2; \
	    exit 1; \
	  fi; \
	  if [ "$$actual" != "$$expected" ]; then \
	    printf 'Expected %s %s, selected %s. Check mise overrides and run make install-docs-apply if needed.\n' "$$tool" "$$expected" "$$actual" >&2; \
	    exit 1; \
	  fi; \
	done

docs-deps-ready: docs-ready
	@test -x node_modules/.bin/textlint || { \
	  printf '%s\n' 'Run make install-docs-apply to install documentation dependencies.' >&2; exit 1; \
	}

docs-lint: docs-deps-ready

$(TASKS): docs-ready
	$(MISE) run $@

# One offline sample per case. GNU time records peak RSS for the test process.
.PHONY: bench-custom
bench-custom:
	GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off go test ./internal/cli -run '^$$' -bench '^BenchmarkCustomScans$$' -benchmem -benchtime=1x -exec '/usr/bin/time -v'
