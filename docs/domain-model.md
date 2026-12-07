# Domain model proposal

| Type | Fields and semantics |
| --- | --- |
| Snapshot | Side, HEAD commit/tree or empty baseline, index manifest inventory digest, capture scope and limitations |
| Dependency identity | Ecosystem, exact case-sensitive Go module path, owning manifest path for declaration scope |
| Dependency version | Original version, declared/effective identity when established, indirect annotation and replacement metadata |
| Dependency change | Before and after presence, kind, directive and indirect changes, references to snapshots |
| Evidence source | Provider and version, source URL or local artifact identity, dataset digest, retrieval time, optional freshness |
| Evidence scope | Snapshot, owning manifest, exact package/version or version interval, scan mode and filters |
| Collection result | Observations, coverage, stable reason codes, sanitized errors |
| Advisory observation | Source ID, aliases, modification time, applicability, record references |
| Planned vulnerability check | Snapshot side, exact module and version, completion or exclusion with reason |
| Advisory comparison | Scoped advisory group, before and after status, transition, comparison limitations |
| Release observation | Module version mapping, upstream/tag, published time, notes and source |
| Go requirement | Project or upstream module Go directive, optional toolchain suggestion, source metadata |
| Review item | Stable rule ID, target, supporting evidence IDs, action text |
| Report | Schema version, both snapshots, network mode, scope, changes, evidence, coverage, planned check completion, stop reasons, checklist |

Dependency presence is separate from vulnerability status. Distinguish known absence from missing or unreadable input. Scope identical dependencies in separate manifests independently and share collection results only for identical provider inputs. A remapped replacement has an effective identity only within the supported declaration scope.

Evidence is an observation. A comparison or checklist item is a derivation with references to observations. Preserve provenance across deduplication. See [evidence rules](specs/evidence.md).
