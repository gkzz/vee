# Architecture proposal

```mermaid
flowchart LR
  G[HEAD and Git index] --> S[gitsnapshot]
  S --> M[gomod declarations and changes]
  M --> Q[review scope and required checks]
  Q --> P[evidence collection and normalization]
  P --> C[comparison and checklist]
  Q --> E[default policy evaluation]
  C --> E
  C --> T[report text and JSON]
  E --> V[snapshot revalidation]
  V --> T
  T --> X[CLI exit status]
```

The root entry point delegates to `internal/cli`. CLI validates flags, creates deadlines, and invokes the review. `gitsnapshot` reads bounded Git objects and emits immutable inputs. `gomod` parses those bytes using x/mod and compares declarations and directives. `review` owns scope and required checks. It also handles comparison, coverage aggregation and deterministic checklist generation. It evaluates the fixed default policy. Policy evaluation records a separate result with evidence references. CLI maps that result to an exit status. `report` owns presentation. `model` contains normalized value types with no provider or I/O dependencies.

Keep packages tied to concrete responsibilities. Add `internal/adapters/osv` for pinned scanner input/output and `internal/adapters/ghrelease` for release ingestion. Keep trusted network decisions in `internal/netpolicy` when the first online provider needs them. Interfaces belong to their consumers. A shared database identity or provenance envelope does not imply a general provider interface. See [renodash package boundaries](migration.md).

Subject to contract validation, run the pinned official OSV-Scanner image in local Docker for eligible checks. The adapter owns network confinement and expected inputs. It validates coverage for the pinned version and reports missing prerequisites while retaining other evidence. Release pagination and upstream mapping belong outside the comparator. Local upstream module metadata provides Go directives without launching a Go command. GitHub access stays behind an optional release adapter. Later evidence packages can sit beside these adapters.

Test capture, normalization and evidence lookup at separate boundaries. Test comparison and rendering separately as well. Report generation can continue after independent provider failures. A failed core snapshot or manifest parse prevents a trustworthy dependency diff.
