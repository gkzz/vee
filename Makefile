.DEFAULT_GOAL := help

MISE := mise
# Keep setup scoped to the docs tools even when mise loads user tools.
DOCS_TOOLS := node pnpm
TASKS := docs-lint versions

.PHONY: help install install-apply install-docs-apply tasks docs-ready $(TASKS)

help:
	@printf '%s\n' \
	  'make install             Preview locked tool and dependency installation' \
	  'make install-apply       Install locked tools and dependencies' \
	  'make install-docs-apply  Install locked documentation tools and dependencies' \
	  'make tasks               List available mise tasks' \
	  'make versions            Show documentation tool versions' \
	  'make docs-lint           Check English documentation with textlint'

install:
	$(MISE) install --locked --dry-run $(DOCS_TOOLS)
	$(MISE) run --dry-run --skip-tools install-docs-deps

install-apply: install-docs-apply

install-docs-apply:
	$(MISE) install --locked $(DOCS_TOOLS)
	$(MISE) run install-docs-deps

tasks:
	$(MISE) tasks

docs-ready:
	@set -e; for tool in $(DOCS_TOOLS); do \
	  $(MISE) which "$$tool" >/dev/null || { \
	    printf '%s\n' 'Run make install-docs-apply to install the locked tools.' >&2; exit 1; \
	  }; \
	done

$(TASKS): docs-ready
	$(MISE) run $@
