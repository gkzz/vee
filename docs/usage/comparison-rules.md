# What a comparison establishes

Use vee to see which dependency entries changed before a commit or in a pull request. A complete result covers the checks you enabled. You still decide whether the update is safe to merge.

## What vee compares

Both comparisons work offline with local Git data. Replace the example branch names `main` and `feature` with your own.

| Comparison | Before committing | When reviewing a pull request |
| --- | --- | --- |
| Command | `vee diff --staged` | `vee diff main...feature` |
| Changes to review | Staged changes | Committed changes on `feature` |
| Before (baseline) | Current commit (`HEAD`), or an empty state before the first commit | Best common ancestor of both branches (merge base) |
| After (target) | Content staged with `git add` (Git index) | Commit at the tip of `feature` |
| Unstaged edits | Ignored | Ignored |
| [Settings](../specs/project-settings.md) with `--config` | From `HEAD`, or none before the first commit | From the merge base |

For a [staged comparison](getting-started.md#run-your-first-comparison), edit a file such as `package.json`, run `git add package.json`, then run `vee diff --staged`. If you edit the file again, vee sees only the version you staged.

For a branch review, both commits and enough history to find a unique merge base must be available locally. Here the branches each have a new commit.

```mermaid
flowchart LR
    shared["Merge base (before)"] --> mainTip["main"]
    shared --> featureTip["feature (after)"]
```

`vee diff main...feature` compares the merge base with the tip of `feature`. It excludes changes made only on `main` after the branches split. Reverse the order (`vee diff feature...main`) to review changes on `main` instead.

In `A...B`, replace `A` with the reference branch (`main`) and `B` with the branch under review (`feature`). Keep the three dots. Either side can also be a [supported revision](commands.md#compare-dependencies) such as a full commit ID.

## Key terms

- A **snapshot** is the repository state on either side of a comparison.
- **Coverage** describes the [files and dependencies vee supports](dependency-coverage.md). **Scope** describes the checks and directories selected for this run.
- A **manifest** is a dependency file such as [`go.mod`](../specs/staged-diff.md), [`package.json`](../specs/package-json.md) or a [mise configuration](../specs/mise.md). A **declaration** is one dependency entry in that file.
- A **confirmed change** is an addition, removal or modification that vee could identify. A **diagnostic** explains a gap in the comparison.
- A **grouped update** combines changes to a tool's requested version in the mise configuration and its locked version in the lockfile. It counts once per pair, even if both versions change.
- **Replay** displays a saved report without reading Git. It cannot reconstruct unrecorded settings or the original exit status.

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
