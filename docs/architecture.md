# Architecture proposal

See the [online review flow](adr/0007-online-review-flow.md) and [OSV decision](adr/0008-osv-query-results.md) for the accepted design. The local detector details below describe the earlier proposal.

```mermaid
flowchart LR
  G[HEAD and Git index] --> S[gitsnapshot]
  S --> M[gomod declarations and changes]
  M --> Q[review scope and required checks]
  Q --> P[detector adapter]
  Q --> R[advisory, release and Go evidence]
  P --> O[normalized observations and coverage]
  Q --> C[required comparisons]
  O --> C
  C --> K[checklist]
  O --> K
  R --> K
  Q --> E[default policy evaluation]
  O --> E
  C --> E
  O --> T[report text and JSON]
  C --> T
  R --> T
  K --> T
  E --> V[snapshot revalidation]
  V --> T
  T --> X[CLI exit status]
```

The root entry point delegates to `internal/cli`. CLI validates flags, creates deadlines, and invokes the review. `gitsnapshot` reads bounded Git objects and emits immutable inputs. `gomod` parses those bytes using x/mod and compares declarations and directives. `review` owns scope and required checks. It also handles comparison, coverage aggregation and deterministic checklist generation. It evaluates the fixed default policy. Policy evaluation records a separate result with evidence references. CLI maps that result to an exit status. `report` owns presentation. `model` contains normalized value types with no provider or I/O dependencies.

Keep packages tied to concrete responsibilities. Add a concrete adapter for the selected detector and `internal/adapters/ghrelease` for release ingestion. Keep trusted network decisions in `internal/netpolicy` when the first online provider needs them. Interfaces belong to their consumers. A shared database identity or provenance envelope does not imply a general provider interface. See [renodash package boundaries](migration.md).

The detector owns matching. Its adapter owns the validated execution profile, input mapping, output decoding and scope reporting. Keep provider-specific data outside the core model. Enrichment keeps its own provenance and can continue after an independent detector failure. Release pagination and upstream mapping belong outside the comparator. Local upstream module metadata provides Go directives without launching a Go command. GitHub access stays behind an optional release adapter. Later evidence packages can sit beside these adapters.

Test capture, normalization and evidence lookup at separate boundaries. Test comparison and rendering separately as well. Report generation can continue after independent provider failures. A failed core snapshot or manifest parse prevents a trustworthy dependency diff.
