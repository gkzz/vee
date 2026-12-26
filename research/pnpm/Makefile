.PHONY: setup test compare known
export REPO BASE HEAD_SHA STAGE OUT
setup:
	@test ! -L node_modules || { echo "Refusing symlinked node_modules" >&2; exit 1; }
	@mkdir -p node_modules
	@for spec in js-yaml@4.3.2 semver@7.8.6 json5@2.2.3; do \
	  name=$${spec%@*}; path="$(CURDIR)/../../node_modules/.pnpm/$$spec/node_modules/$$name"; \
	  test -d "$$path" || { echo "Missing cached $$spec"; exit 1; }; \
	  local_path="node_modules/$$name"; \
	  if test -e "$$local_path" || test -L "$$local_path"; then \
	    test "$$local_path" -ef "$$path" || { echo "Expected $$local_path to point to cached $$spec" >&2; exit 1; }; \
	  else \
	    ln -s "$$path" "$$local_path" || exit 1; \
	  fi; \
	done

.PHONY: summary-test summary
export SHOW_COUNTS
summary:
	@$(MAKE) -s -C summary run

summary-test:
	@$(MAKE) -s -C summary test

test:
	@node setup.test.mjs
	@node fixtures.mjs
compare:
	@node diff.mjs "$$REPO" "$$BASE" "$$HEAD_SHA" "$$STAGE"
known:
	@bash known.sh "$$REPO" "$$OUT"

.PHONY: impact policy trial-test
export BEFORE AFTER HISTORY
impact:
	@node trial.mjs "$@"
trial-test: policy-test
	$(call with_policy,node trial.test.mjs)
test: trial-test

.PHONY: policy-test policy-fmt
policy trial-test policy-test policy-fmt: export GOTOOLCHAIN := local
policy trial-test policy-test policy-fmt: export GOWORK := off
policy trial-test policy-test policy-fmt: export GOPROXY := off

define with_policy
	@set -eu; dir=$$(mktemp -d); trap 'rm -rf "$$dir"' EXIT; \
	go build -C policy -buildvcs=false -o "$$dir/policy" .; \
	POLICY_BIN="$$dir/policy" $(1)
endef

policy:
	$(call with_policy,node trial.mjs policy)

policy-test:
	go test -C policy -count=1 ./...
	go vet -C policy ./...
	@files=$$(cd policy && gofmt -l *.go) && test -z "$$files"

policy-fmt:
	cd policy && gofmt -w *.go

.PHONY: test-action
test-action:
	@bash action.test.sh
