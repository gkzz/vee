# Architecture

<a id="architecture-proposal"></a>

vee reviews staged Go dependency changes before a commit. It compares the
versions in Git HEAD and the index to show which advisories appeared, persisted
or disappeared. An upgrade can pass even when an existing advisory persists.

The [online review design](adr/0007-online-review-flow.md) uses OSV for
vulnerability lookups. The CLI retains the
[local evidence workflow](specs/offline-vuln.md) and its tests. That path falls outside the
supported design. See the [README](../README.md#use) for a first review.

## Review flow

```mermaid
flowchart TD
    G[Git HEAD and index] --> S[Identify changed Go declarations]
    S --> A[Check scope and lookup permissions]
    A -->|Approved public targets| O[Query OSV]
    A -->|No eligible targets| C[Check coverage and compare advisories]
    O --> C
    C --> P[Apply default policy]
    S -.-> E[Evaluate supporting checks]
    F[Local files with Go metadata and release notes] -.-> E
    P --> D[Prepare report]
    E -.->|Advisory only| D
    C -.->|Findings and gaps| D
    D --> V[Revalidate Git snapshot]
    V --> R[Text or JSON report and exit status]
```

Solid arrows show the review sequence. Dotted arrows show data flow.
Every completed review applies policy before revalidating the snapshot.

For example, suppose you approve an OSV lookup for the current version
but omit the staged version. vee can query the approved target. It still
blocks the review because it cannot compare both versions. Permissions
apply only to the current invocation. To retry, pass `--allow-osv` again
and repeat `--allow-osv-target` for both public versions.

## What vee reviews

The review covers changes to `require` versions in regular staged `go.mod`
files, including additions and removals. Before and After refer to declarations
in HEAD and the index, respectively. Unstaged edits are not review inputs.
Unsupported declaration contexts, workspace changes, or ambiguous manifest
correspondence can leave the review incomplete.

The review does not determine the selected module graph, transitive dependency
changes, vulnerable-code reachability, API compatibility, or build results.
See the [Git snapshot contract](specs/git-snapshot.md) for scope and revalidation.

## Evidence and trust boundaries

| Check | Source | Affects blocking policy? |
| --- | --- | --- |
| [Vulnerability comparison](specs/online-osv.md) | OSV API during review | Yes |
| [Upstream Go requirements](specs/go-requirements.md) | Go Module Proxy evidence file | No |
| [Version metadata and age](specs/version-metadata.md) | Go Module Proxy evidence file | No |
| [Retraction status](specs/retraction.md) | Go Module Proxy evidence file | No |
| [Release notes](specs/release-notes.md) | GitHub evidence file for explicitly mapped repositories | No |

The `vee evidence` commands collect optional supporting evidence separately.
Review reads the files you supply. A newer upstream Go directive or missing release
notes can prompt further investigation without blocking the change.

### Vulnerability lookups

OSV maintains advisory data and matches versions. vee selects targets,
validates results, compares findings and applies policy.

- Pass `--allow-osv` to permit requests to OSV for this invocation. Repeat
  `--allow-osv-target MODULE@VERSION` for each public version you approve.
  Repository files cannot grant permission. vee excludes modules matching
  `GOPRIVATE` in the process environment even if you list them.
- vee sends eligible Before and After targets in one initial batch. A proven
  absence needs no query. Two manifests can share a lookup for the same
  module version while retaining separate results.
- Partial results can show findings while coverage remains incomplete.
  vee compares advisory IDs and checks explicit aliases when necessary.
  It never fills gaps with observations from another review.

OSV exposes no fixed database revision for the comparison. Even within one
batch, vee cannot guarantee that all queries saw the same database state.
An empty completed lookup means OSV returned no matches for that version
at that time. Other vulnerabilities may exist.

See the [online OSV contract](specs/online-osv.md) for pagination, identity
checks and failure handling. See the [network policy](specs/network-policy.md)
and [threat model](threat-model.md) for data exposure and trust assumptions.

## How vee decides

<a id="decisions-and-limits"></a>

The [domain model](domain-model.md) distinguishes findings, coverage,
comparisons and policy. A new advisory can block an update. A missing
required observation or unresolved advisory identity can also block it,
even when the report lists no new advisories.

| Exit status | Meaning |
| --- | --- |
| `0` | ALLOW — The reviewed declarations passed the default policy. |
| `1` | Execution failed, including snapshot revalidation or output failure. |
| `2` | Invalid invocation. |
| `3` | BLOCK — Unsupported scope or incomplete required evidence or comparison. |
| `4` | BLOCK — Only newly reported advisories block the review. |
| `130` | The user interrupted the review. |

If one change introduces an advisory and another lacks required evidence,
vee returns `3`. The JSON report keeps both reasons in `blocking_reasons`.
Check the process status first. If [snapshot revalidation](specs/git-snapshot.md#snapshot-revalidation)
detects a change, vee returns `1`. Policy reasons describe the original snapshot.
vee can miss changes you undo before the second capture or make afterward.

When scope is supported and no checks are required, vee can allow the
review without external requests. ALLOW applies only to the reviewed
declarations, available evidence and current policy. It cannot guarantee
security or compatibility.

[Suggested checks](specs/cli.md#review-checklist) identify questions for
the developer. Blocked online reviews include [recovery guidance](specs/cli.md#recovery-guidance).
See the [CLI contract](specs/cli.md#default-policy-and-exit-status) for
the full exit status rules.

## Implementation boundaries

<a id="package-boundaries"></a>

The table describes the current implementation. [ADR 0009](adr/0009-package-boundaries.md) describes the planned separation of local comparison, update discovery and service adapters.

| Package | Responsibility |
| --- | --- |
| [`internal/cli`](specs/internal/cli/README.md) | Command dispatch and evidence acquisition. |
| [`internal/staged`](specs/internal/staged/README.md) | Git snapshot capture and revalidation. |
| [`internal/diff`](specs/internal/diff/README.md) | Local Go declaration comparison and manifest pairing. |
| [`internal/review`](specs/internal/review/README.md) | Evidence evaluation, comparisons, policy and reports. |
| [`internal/adapter/osv`](specs/internal/adapter/osv/README.md) | OSV API requests and response validation. |
| [`internal/evidence`](specs/internal/evidence/README.md) | Local evidence validation and storage. |
| [`internal/adapter/github`](specs/internal/adapter/github/README.md) | GitHub metadata access. |
| [`internal/githubrepo`](specs/internal/githubrepo/README.md) | GitHub repository identifiers. |

## Design references

- [Product specifications](specs/README.md) define behavior across packages.
- [Package specifications](specs/internal/README.md) connect contracts to implementation and tests.
- The [ADR index](adr/README.md) traces earlier proposals and accepted decisions.
- [ADR 0007](adr/0007-online-review-flow.md) explains the online workflow.
- [ADR 0008](adr/0008-osv-query-results.md) explains the OSV provider choice and its limits.
- [Configurable policy](https://github.com/gkzz/vee/discussions/75) remains a proposal.
