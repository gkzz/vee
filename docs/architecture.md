# Architecture proposal

```mermaid
flowchart LR
  G[HEAD and Git index] --> S[gitsnapshot]
  S --> M[gomod declarations and changes]
  M --> R[review]
  P[trusted local evidence and optional release fetch] --> R
  R --> T[report text and JSON]
```

The root entry point delegates to `internal/cli`. CLI validates flags, creates deadlines, and invokes the review. `gitsnapshot` reads bounded Git objects and emits immutable inputs. `gomod` parses those bytes using x/mod and compares declarations and directives. `review` owns comparison, coverage aggregation, and deterministic checklist generation. `report` owns presentation. `model` contains normalized value types with no provider or I/O dependencies.

Keep packages tied to concrete responsibilities. Add `internal/adapters/osv` for pinned scanner input/output and `internal/adapters/ghrelease` for release ingestion. Keep trusted network decisions in `internal/netpolicy` when the first online provider needs them. Interfaces belong to their consumers. A shared database identity or provenance envelope does not imply a general provider interface. See [renodash package boundaries](migration.md).

Run the pinned official OSV-Scanner image in local Docker for planned vulnerability checks. The adapter owns network confinement, expected inputs and version-specific coverage validation, and reports missing prerequisites without discarding other evidence. Release pagination and upstream mapping belong outside the comparator. Local upstream module metadata provides Go directives without launching a Go command. GitHub access stays behind an optional release adapter. Later evidence packages can sit beside these adapters.

Treat capture, normalization, evidence lookup, comparison, and rendering as separate test seams. Report generation can continue after independent provider failures. A failed core snapshot or manifest parse prevents a trustworthy dependency diff.
