# vee specifications

These specifications describe the behavior and limits of vee. Start with the [architecture](../architecture.md) for the review flow and the [project README](../../README.md) for usage.

[Online OSV review](online-osv.md) is the supported vulnerability workflow. The CLI retains the [local review implementation](offline-vuln.md) and its tests outside the supported scope. [ADR 0007](../adr/0007-online-review-flow.md) explains this distinction. [ADR 0008](../adr/0008-osv-query-results.md) explains the choice of OSV.

See [staged comparison](staged-diff.md) and [revision comparison](revision-diff.md) for local changes without policy checks.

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

## Supporting checks

The CLI implements these checks using separately prepared evidence files. Their findings and coverage gaps cannot block a review on their own.

| Check | Specification |
| --- | --- |
| Upstream Go version requirements | [Go requirements](go-requirements.md) |
| Version movement, classification and publication metadata | [Version metadata](version-metadata.md) |
| Retraction observations | [Retraction evidence](retraction.md) |
| Published release notes and their coverage | [GitHub release notes](release-notes.md) |

## Specification lifecycle

The product and package specifications retained during the migration describe existing behavior. They predate the Discussion approval process and have no recorded **Approved** status. The accepted ADRs establish design decisions. They do not establish approval of each specification’s acceptance criteria.

Once the originating Discussion records agreement on scope and acceptance criteria, mark the specification **Approved** and link to that Discussion. Write the specification on the implementation branch before writing tests. Merge the specification, implementation and tests together. See the [TDD workflow](../tdd.md).

The original proposals remain in GitHub Discussions. See [MVP](https://github.com/gkzz/vee/discussions/70), [Git snapshot](https://github.com/gkzz/vee/discussions/71), [Network policy](https://github.com/gkzz/vee/discussions/72), [Evidence](https://github.com/gkzz/vee/discussions/73), [CLI](https://github.com/gkzz/vee/discussions/74) and [Configurable review policy](https://github.com/gkzz/vee/discussions/75).

## Implementation entry points

[Executable](../../cmd/vee/main.go) → [CLI dispatch](../../internal/cli/cli.go) → [Review](../../internal/review/review.go)

Follow the [package specifications](internal/README.md) from each contract to the source and regression tests. For example, the [review package](internal/review/README.md) links the OSV comparison rules to the implementation and tests.

See the [documentation index](../README.md) for development guides and the [ADR index](../adr/README.md) for decision history.
