# ADR 0010. Focus vee on deterministic dependency diffs

Status — Accepted, 2026-12-18. See [Discussion #107](https://github.com/gkzz/vee/discussions/107).

## Context

Developers inspect staged dependency changes before committing and review pull requests in CI, including updates from Renovate and Dependabot. Both workflows can use local Git snapshots. Vulnerability assessment, external metadata and scanner policies add maintenance work to both.

## Decision

Limit vee to extracting, classifying and presenting changes to direct and indirect requirements declared in `go.mod`. Compare HEAD with the index or a merge base with a target commit. Run offline and keep a stable JSON schema and exit status contract. Delegate scanning, external queries and risk assessment to dedicated tools.

## Alternatives

Keeping the review engine preserves integrated checks but retains provider and policy complexity. Pluggable scanners still require contracts for configuration, failures and results. Local comparison alone meets both workflows with reproducible inputs and a smaller test surface.

## Consequences

Identical inputs yield reproducible results independent of external services and the update source. Callers supply the necessary Git history and integrate any security checks separately. vee cannot guarantee vulnerability absence, compatibility or upgrade safety.

## Related decisions

This decision supersedes [ADR 0007](0007-online-review-flow.md) and [ADR 0008](0008-osv-query-results.md). It retains the independent comparison boundary from [ADR 0009](0009-package-boundaries.md) and retires update discovery and service adapters.

[ADR 0011](0011-package-json.md) added npm declarations. [ADR 0013](0013-mise.md) added mise tools. Both extend the original Go-only scope and keep local, deterministic comparison.

[PR #108](https://github.com/gkzz/vee/pull/108) removed the review engine. The [archive tag](https://github.com/gkzz/vee/tree/archive/review-engine-v1) preserves the previous implementation. See the [comparison specifications](../../specs/README.md) for the current contract.
