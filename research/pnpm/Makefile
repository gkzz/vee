.PHONY: install-apply test compare known
export REPO BASE HEAD_SHA STAGE OUT
install-apply:
	@test ! -L node_modules || { echo "Refusing symlinked node_modules" >&2; exit 1; }
	pnpm install --frozen-lockfile --ignore-scripts

.PHONY: summary-test summary-unit-test summary
.PHONY: root-details
root-details: export GOWORK := off
root-details: export GOTOOLCHAIN := local
root-details: export GOPROXY := off
root-details:
	$(call with_graph,"$$GRAPH_BIN" --selected-roots)

export SHOW_COUNTS
summary:
	@$(MAKE) -s -C summary run

summary-test: summary-unit-test test-action
summary-unit-test:
	@$(MAKE) -s -C summary unit-test

.PHONY: graph-test parity-test
parity-test:
	@node parity.test.mjs

graph-test: parity-test
	@node setup.test.mjs
	$(call with_graph,node fixtures.mjs)
compare:
	$(call with_graph,node diff.mjs "$$REPO" "$$BASE" "$$HEAD_SHA" "$$STAGE")
known:
	$(call with_graph,bash known.sh "$$REPO" "$$OUT")

.PHONY: impact policy trial-test
export BEFORE AFTER HISTORY
impact:
	$(call with_graph,node trial.mjs "$@")
trial-test: policy-test
	$(call with_policy,node trial.test.mjs)
test: graph-test trial-test

.PHONY: policy-test policy-fmt
policy trial-test policy-test policy-fmt compare known impact graph-test test: export GOTOOLCHAIN := local
policy trial-test policy-test policy-fmt compare known impact graph-test test: export GOWORK := off
policy trial-test policy-test policy-fmt compare known impact graph-test test: export GOPROXY := off

define with_graph
	@set -eu; dir=$$(mktemp -d); trap 'rm -rf "$$dir"' EXIT; \
	go build -C summary -tags private -mod=readonly -buildvcs=false -o "$$dir/graph" .; \
	export GRAPH_BIN="$$dir/graph"; $(1)
endef

define with_policy
$(call with_graph,go build -C policy -buildvcs=false -o "$$dir/policy" .; POLICY_BIN="$$dir/policy" $(1))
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
	@$(MAKE) -s -C summary action-test

# Local only. Requires the migration history and the pinned sibling checkouts.
.PHONY: parity
parity: export GOTOOLCHAIN := local
parity: export GOWORK := off
parity: export GOPROXY := off
parity: export GOSUMDB := off
parity:
	$(call with_graph,node parity.mjs)
