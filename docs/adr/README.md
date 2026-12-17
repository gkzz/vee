# Architecture decisions

Architecture decision records (ADRs) explain why vee uses a design and which trade-offs it accepts. For current behavior, see the [architecture](../architecture.md) and [specifications](../specs/README.md).

## Accepted decisions

| ADR | Decision | Current specification | Discussion |
| --- | --- | --- | --- |
| [0007](0007-online-review-flow.md) | Support online vulnerability review and retain the local implementation outside the supported scope. | [CLI](../specs/cli.md), [online OSV](../specs/online-osv.md) | [#76](https://github.com/gkzz/vee/discussions/76) |
| [0008](0008-osv-query-results.md) | Delegate online vulnerability matching to OSV and compare completed lookups within one initial batch. | [Online OSV](../specs/online-osv.md), [network policy](../specs/network-policy.md) | [#77](https://github.com/gkzz/vee/discussions/77) |
| [0009](0009-package-boundaries.md) | Separate local comparison, update discovery and service adapters. | [Current packages](../specs/internal/README.md), [network policy](../specs/network-policy.md) | [#98](https://github.com/gkzz/vee/discussions/98) |

## Proposal history

Discuss designs in [GitHub Discussions](https://github.com/gkzz/vee/discussions). The original proposals remain available as [ADR 0001](https://github.com/gkzz/vee/discussions/65), [ADR 0002](https://github.com/gkzz/vee/discussions/66), [ADR 0003](https://github.com/gkzz/vee/discussions/67), [ADR 0004](https://github.com/gkzz/vee/discussions/68) and [ADR 0005](https://github.com/gkzz/vee/discussions/69).

## Reading and updating records

- Record an **Accepted** decision here with its rationale, alternatives and a link to the discussion. Keep existing ADR numbers.
- When a new decision replaces an accepted one, mark the old decision **Superseded** and link to its replacement. If only part changes, identify the affected scope. Preserve the original rationale and alternatives.
- Keep command flags, report fields, validation rules and acceptance cases in the [specifications](../specs/README.md). Follow the [writing guide](../writing.md) for evidence claims.
