# vee specifications

These specifications describe the behavior and limits of vee. Start with the [architecture](../architecture.md) for the review flow and the [project README](../../README.md) for usage.

[Online OSV review](online-osv.md) is the supported vulnerability workflow. The CLI retains the [local review implementation](offline-vuln.md) and its tests outside the supported scope. [ADR 0007](../adr/0007-online-review-flow.md) explains this distinction. [ADR 0008](../adr/0008-osv-query-results.md) explains the choice of OSV.

## Review behavior

| Question | Specification |
| --- | --- |
| Which changes are reviewed? | [Git snapshot](git-snapshot.md#implemented-contract) |
| What can block a review? | [CLI](cli.md#default-policy-and-exit-status) |
| How are advisory observations collected and compared? | [Online OSV lookups](online-osv.md) |
| What establishes coverage and comparability? | [Online OSV evidence](evidence.md#online-osv-profile) |
| What data may leave the local machine? | [OSV requests](network-policy.md#online-osv-requests) and [network policy](network-policy.md) |
| What should I investigate after a review? | [Suggested checks](cli.md#review-checklist) |
| Why did the review block and how do I retry? | [Blocking reasons and recovery](cli.md#recovery-guidance) |
| How do I run vee during a commit? | [Pre-commit integration](cli.md#pre-commit-integration) |

The Git snapshot, CLI, evidence and network policy documents also contain earlier or deferred design. Read their scope notes and the implemented contracts for the current behavior.

## Supporting checks

The CLI implements these checks using separately prepared evidence files. Their findings and coverage gaps cannot block a review on their own.

| Check | Specification |
| --- | --- |
| Upstream Go version requirements | [Go requirements](go-requirements.md) |
| Version movement, classification and publication metadata | [Version metadata](version-metadata.md) |
| Retraction observations | [Retraction evidence](retraction.md) |
| Published release notes and their coverage | [GitHub release notes](release-notes.md) |

## Retained and proposed design

| Document | Scope |
| --- | --- |
| [Offline vulnerability review](offline-vuln.md) | The CLI retains local evidence import and evaluation outside the supported workflow. |
| [MVP](mvp.md) | The original plan includes [workspace semantics](mvp.md#supported-workspace-semantics) beyond the implemented scope. |
| [Configurable review policy](../research/upgrade-review-policy.md) | This proposal explores future policy settings. |

## Implementation entry points

[Executable](../../cmd/vee/main.go) → [CLI dispatch](../../internal/cli/cli.go) → [Review](../../internal/review/review.go)

Follow the [package specifications](internal/README.md) from each contract to the source and regression tests. For example, the [review package](internal/review/README.md) links the OSV comparison rules to the implementation and tests.

See the [documentation index](../README.md) for development guides and the [ADR index](../adr/README.md) for decision history.
