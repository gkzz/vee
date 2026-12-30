# Architecture decisions

Architecture decision records (ADRs) explain why vee uses a design and which trade-offs it accepts. For current behavior, see the [architecture](../architecture.md) and [specifications](../../specs/README.md).

## Accepted decisions

Use [ADR 0022](0022-simplicity.md) to assess how much users need to learn to use a feature.

| ADR | Decision | Current specification | Discussion |
| --- | --- | --- | --- |
| [0009](0009-package-boundaries.md) | Keep local comparison independent from update discovery and service adapters. | [Current comparison packages](../../specs/internal/README.md). Discovery and adapter details are historical. | [#98](https://github.com/gkzz/vee/discussions/98) |
| [0010](0010-deterministic-dependency-diffs.md) | Focus vee on deterministic dependency diffs. | [Comparison contracts](../../specs/README.md) | [#107](https://github.com/gkzz/vee/discussions/107) |
| [0011](0011-package-json.md) | Extend ADR 0010 to npm declarations. | [package.json contract](../../specs/package-json.md) | [#117](https://github.com/gkzz/vee/discussions/117) |
| [0012](0012-shared-report.md) | Share one comparison report across text and JSON. | [Report contract](../../specs/staged-diff.md#json-output) | [#120](https://github.com/gkzz/vee/discussions/120) |
| [0013](0013-mise.md) | Compare supported mise tool declarations from local Git snapshots. | [mise contract](../../specs/mise.md) and [lock comparison](../../specs/mise-lock.md) | [#119](https://github.com/gkzz/vee/discussions/119) |
| [0014](0014-report-consumers.md) | Separate dependency comparison from report consumers. | [Report contract](../../specs/staged-diff.md#json-output) and [saved report replay](../../specs/show.md). The job summary contract remains open. | [#123](https://github.com/gkzz/vee/discussions/123) |
| [0015](0015-go-package-layout.md) | Keep a flat Go package layout for comparison and reporting. | [Current package contracts](../../specs/internal/README.md) | [#126](https://github.com/gkzz/vee/discussions/126) |
| [0016](0016-vee-diff-action.md) | Keep workflow policy with callers of the vee-diff composite action. | [Action inputs](../../usage/github-actions.md) and [checks](../testing.md#renovate-trial-in-vee). Release distribution remains open. | [#173](https://github.com/gkzz/vee/discussions/173), [#194](https://github.com/gkzz/vee/discussions/194) |
| [0017](0017-project-settings.md) | Require explicit opt-in for project settings. | [Project settings](../../specs/project-settings.md) | [Discussion #185](https://github.com/gkzz/vee/discussions/185#discussioncomment-20654034) |
| [0018](0018-release-labels.md) | Separate automatic labeling, PR classification and release inclusion. | [Implementation and manual review](https://github.com/gkzz/vee/issues/115) | [#195](https://github.com/gkzz/vee/discussions/195) |
| [0019](0019-research-checks.md) | Separate research checks from documentation and product checks. | [Research checks](../testing.md#pnpm-research-checks) | [#237](https://github.com/gkzz/vee/discussions/237) |
| [0020](0020-pnpm-traversal.md) | Share pnpm research traversal in Go. | [Traversal baseline](../../../research/pnpm/testdata/traversal/README.md) | [#248](https://github.com/gkzz/vee/discussions/248) |
| [0021](0021-pnpm-graph-package.md) | Extract pnpm graph traversal within the research module. | [Traversal baseline](../../../research/pnpm/testdata/traversal/README.md) | [#310](https://github.com/gkzz/vee/discussions/310) |
| [0022](0022-simplicity.md) | Design vee for simplicity. | [GitHub Actions](../../usage/github-actions.md) | [#328](https://github.com/gkzz/vee/discussions/328) |
| [0023](0023-experimental-docs.md) | Keep experimental instructions separate from supported usage. | [pnpm experiment](../../experimental/pnpm.md) | [#340](https://github.com/gkzz/vee/discussions/340) |
| [0024](0024-json-v6.md) | Switch JSON readers and writers to v6 together. | [Migration checks](../../specs/report-scope-v6.md#migration-checks) | [#346](https://github.com/gkzz/vee/discussions/346#discussioncomment-20893049) |
| [0025](0025-parser-selection.md) | Share path selection between Git capture and comparison. | [Diff package](../../specs/internal/diff/README.md) | [#358](https://github.com/gkzz/vee/discussions/358#discussioncomment-20913857) |
| [0026](0026-manager-factory.md) | Build independent checks with a shared manager factory. | [Manager package](../../specs/internal/manager/README.md) | [#368](https://github.com/gkzz/vee/discussions/368#discussioncomment-20914984) |

## Superseded decisions

[ADR 0010](0010-deterministic-dependency-diffs.md) supersedes both online review decisions.

| ADR | Decision | Current specification | Discussion |
| --- | --- | --- | --- |
| [0007](0007-online-review-flow.md) | Online vulnerability review and retained local review implementation. | Historical scope. See [archive tag](https://github.com/gkzz/vee/tree/archive/review-engine-v1/docs/specs). | [#76](https://github.com/gkzz/vee/discussions/76) |
| [0008](0008-osv-query-results.md) | Delegate online vulnerability matching to OSV. | Historical scope. See [archive tag](https://github.com/gkzz/vee/tree/archive/review-engine-v1/docs/specs). | [#77](https://github.com/gkzz/vee/discussions/77) |

## Proposal history

Discuss designs in [GitHub Discussions](https://github.com/gkzz/vee/discussions). The original proposals remain available as [ADR 0001](https://github.com/gkzz/vee/discussions/65), [ADR 0002](https://github.com/gkzz/vee/discussions/66), [ADR 0003](https://github.com/gkzz/vee/discussions/67), [ADR 0004](https://github.com/gkzz/vee/discussions/68) and [ADR 0005](https://github.com/gkzz/vee/discussions/69).

## Reading and updating records

- Record an **Accepted** decision here with its rationale, alternatives and a link to the discussion. Keep existing ADR numbers.
- When a new decision replaces an accepted one, mark the old decision **Superseded** and link to its replacement. If only part changes, identify the affected scope. Preserve the original rationale and alternatives.
- Keep command flags, report fields, validation rules and acceptance cases in the [specifications](../../specs/README.md). Follow the [writing guide](../writing.md) for evidence claims.
