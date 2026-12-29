# What a comparison establishes

A complete comparison answers a narrow question. Which declarations changed in the selected snapshots and enabled checks? It can help you review a pull request. You still decide whether the update is safe to merge.

## What vee compares

Review [Go requirements](../specs/staged-diff.md), [npm declarations](../specs/package-json.md) and [mise tools](../specs/mise.md) locally before committing or in CI. Both [comparison modes](commands.md#compare-dependencies) work offline with local Git objects. CI must supply both commits and enough history for a unique merge base.

| Comparison | `--staged` | `A...B` |
| --- | --- | --- |
| Baseline | HEAD or an empty snapshot before the first commit | Unique merge base of A and B |
| Target | Git index | Commit B |
| Unstaged edits | Ignored | Ignored |
| [Settings](../specs/project-settings.md) with `--config` | HEAD or no settings before the first commit | Merge base |
| Typical use | Before a commit | Pull request review |

## Key terms

- A **snapshot** is one side of a comparison. Staged mode compares HEAD with the selected index. Revision mode compares the merge base with the target commit.
- **Scope** means the enabled checks and selected directories. A complete result can have zero changes even if an unsupported file changed.
- **Replay** displays a saved report without reading Git. It cannot reconstruct unrecorded settings or the writer's exit status.
- A **manifest** is a regular `go.mod`, `package.json` or supported mise configuration file at a repository-relative path.
- A **requirement change** or **dependency change** records the declaration before and after comparison. A missing value means an addition or removal.
- A mise **requested version** is the value declared in a configuration file. A **locked version** is the recorded resolution in its paired lockfile. The opt-in [mise lock comparison](../specs/mise-lock.md) matches these values within each selected pair. A grouped update counts once within a pair and is omitted from regular changes to avoid double counting.
- A **diagnostic** describes why some input could not be compared completely.

## Matching and version ordering

Within a matched file pair, vee matches names in the same declaration type first. A unique transition between Go declaration types or npm sections can produce one modification. A type change can leave the value unchanged.

Go uses semantic version ordering. For npm and mise, vee orders exact numeric `x.y.z` versions. Other distinct requests, including ranges and aliases, have unknown ordering.

## Completeness

Check [dependency coverage](dependency-coverage.md) to identify the selected inputs. A diagnostic marks a gap within that scope. Independent changes can still appear in [incomplete reports](outputs.md#incomplete-reports).

## What vee does not compare

vee compares Go, npm and mise dependency declarations across local Git snapshots. The following tasks fall outside its scope.

- scan for vulnerabilities or assess security risk
- query external services or read release metadata
- resolve dependency graphs or identify available updates
- decide whether a change is safe or should be committed
- resolve npm ranges, read lockfiles beyond the [supported mise pairs](../specs/mise-lock.md) or run package managers
- add policy engines or plugins

## Related specifications and design decisions

See the [comparison specifications](../specs/README.md) for supported declarations. Optional project settings apply only when a caller passes `--config`. The [roadmap](../development/roadmap.md) covers planned report output. [Discussion #124](https://github.com/gkzz/vee/discussions/124) records the earlier deferral.

See [ADR 0010](../development/adr/0010-deterministic-dependency-diffs.md) for product scope, [ADR 0011](../development/adr/0011-package-json.md) for npm and [ADR 0013](../development/adr/0013-mise.md) for mise.
