.PHONY: install-apply test compare known
export REPO BASE HEAD_SHA STAGE OUT
install-apply:
	@test ! -L node_modules || { echo "Refusing symlinked node_modules" >&2; exit 1; }
	pnpm install --frozen-lockfile --ignore-scripts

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
