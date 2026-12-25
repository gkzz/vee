.PHONY: setup test compare known
export REPO BASE HEAD_SHA STAGE OUT
setup:
	@mkdir -p node_modules
	@for spec in js-yaml@4.3.2 semver@7.8.6; do \
	  name=$${spec%@*}; path="$(CURDIR)/../../node_modules/.pnpm/$$spec/node_modules/$$name"; \
	  test -d "$$path" || { echo "Missing cached $$spec"; exit 1; }; \
	  test -e "node_modules/$$name" || ln -s "$$path" "node_modules/$$name" || exit 1; \
	done
test:
	@node fixtures.mjs
compare:
	@node diff.mjs "$$REPO" "$$BASE" "$$HEAD_SHA" "$$STAGE"
known:
	@bash known.sh "$$REPO" "$$OUT"
