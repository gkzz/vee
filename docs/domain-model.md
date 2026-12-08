# Domain model proposal

| Type | Fields and semantics |
| --- | --- |
| Snapshot | Side, HEAD commit/tree or empty baseline, index manifest inventory digest, capture scope and limitations |
| Dependency identity | Ecosystem, exact case-sensitive Go module path, owning manifest path for declaration scope |
| Dependency version | Original version, declared/effective identity when established, indirect annotation and replacement metadata |
| Dependency change | Before and after presence, kind, directive and indirect changes, references to snapshots |
| Evidence source | Provider and version, source URL or local artifact identity, dataset digest, acquisition time, source update time when available, freshness |
| Evidence scope | Snapshot, owning manifest, exact package/version or version interval, detection mode, reported scope and filters |
| Collection result | Observations, coverage, execution status, limitations, stable reason codes, sanitized errors |
| Advisory observation | Source ID, aliases, modification time, provider-reported status, record references |
| Manifest correspondence | Before and after paths, pairing basis or proven one-sided presence, ambiguity reason |
| Review scope | Changed declarations and potentially affected targets within captured manifest scopes |
| Required vulnerability check | Scoped dependency, required sides and comparison, proven absence or reason a side is excluded, unsupported or unresolved |
| Planned vulnerability check | Eligible snapshot side, provider input scope, target identities when available, execution completion and coverage reasons |
| Advisory comparison | Scoped advisory group, before and after status, transition, comparison limitations |
| Release observation | Module version mapping, upstream/tag, published time, notes and source |
| Go requirement | Project or upstream module Go directive, optional toolchain suggestion, source metadata |
| Review item | Stable rule ID, target, supporting evidence IDs, action text |
| Policy result | Allow or block, stable stop reasons, references to required checks and confirmed transitions |
| Report | Schema version, both snapshots, network mode, scope, changes, evidence, coverage, requirements, execution status, policy result, checklist |

Dependency presence is separate from vulnerability status. Distinguish known absence from missing or unreadable input. Scope identical dependencies in separate manifests independently. Share collection results only for identical provider inputs. A remapped replacement has an effective identity only within the supported declaration scope.

Evidence is an observation. A comparison or checklist item is a derivation with references to observations. Preserve provenance across deduplication. See [evidence rules](specs/evidence.md).
