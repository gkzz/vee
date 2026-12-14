# Architecture decisions

Architecture decision records (ADRs) explain why vee uses a design and which trade-offs it accepts. For current behavior, see the [architecture](../architecture.md) and [specifications](../specs/README.md).

## Accepted decisions

| ADR | Decision | Current specification |
| --- | --- | --- |
| [0007](0007-online-review-flow.md) | Support online vulnerability review and retain the local implementation outside the supported scope. | [CLI](../specs/cli.md), [online OSV](../specs/online-osv.md) |
| [0008](0008-osv-query-results.md) | Delegate online vulnerability matching to OSV and compare completed lookups within one initial batch. | [Online OSV](../specs/online-osv.md), [network policy](../specs/network-policy.md) |

## Earlier proposals

ADRs 0001–0005 remain Proposed. Some ideas carry over to the online workflow. The links below show where the current design differs.

| ADR | Decision area | Relationship to the current design |
| --- | --- | --- |
| [0001](0001-product-direction.md) | Staged dependency review | The [implemented scope](../specs/git-snapshot.md#implemented-contract) covers staged declarations. The proposal also describes planned workspace support. |
| [0002](0002-existing-tool-integration.md) | Reuse targeted tools | The original OSV-Scanner and Docker adoption plan is historical. See the [provider comparison](../research/go-vulnerability-sources.md) and [ADR 0008](0008-osv-query-results.md). |
| [0003](0003-evidence-model.md) | Separate observations and coverage | The [online comparison](../specs/evidence.md#online-osv-profile) uses one initial batch without a shared database revision. [Local evidence](../specs/offline-vuln.md#evidence-format) has separate freshness rules. |
| [0004](0004-network-policy.md) | Local inputs and network limits | The caller must approve [OSV requests](../specs/network-policy.md#online-osv-requests). The earlier Docker profile applies only to a proposed local detector. |
| [0005](0005-delegate-vulnerability-detection.md) | Delegate detection to established providers | OSV handles online matching. Offline providers still need to meet the [scanner adoption criteria](../specs/evidence.md#scanner-adoption-gate). |

## Reading and updating records

- **Proposed** records describe a design under consideration. **Accepted** records document an approved choice. Check the specifications and tests for implementation and verification.
- When a new decision replaces an accepted one, mark the old decision **Superseded** and link to its replacement. If only part changes, identify the affected scope. Preserve the original rationale and alternatives.
- Keep command flags, report fields, validation rules and acceptance cases in the [specifications](../specs/README.md). Follow the [writing guide](../writing.md) for evidence claims.
