# What a comparison establishes

Use vee to see which dependency entries changed before a commit or in a pull request. A complete result covers the checks you enabled. You still decide whether the update is safe to merge.

## What vee compares

Both comparisons check [Go](../specs/staged-diff.md), [npm](../specs/package-json.md) and [mise](../specs/mise.md) dependencies offline using local Git data. Replace the example branch names `main` and `feature` with your own.

| Comparison | Before committing | When reviewing a pull request |
| --- | --- | --- |
| Command | `vee diff --staged` | `vee diff main...feature` |
| Before | Last commit | Where `feature` and `main` diverged |
| After | Files staged with `git add` | Latest commit on `feature` |

**Before committing**, [stage a file](getting-started.md#run-your-first-comparison) such as `package.json` with `git add package.json`. If you edit it again, vee compares only the staged version (the Git index) with the last commit (`HEAD`). Before the first commit, vee starts from an empty state.

**For a pull request**, vee compares committed changes only. It ignores staged and unstaged edits. You need both branches and enough local history to find a unique best common ancestor (the merge base). In this example, each branch has one new commit.

```mermaid
flowchart LR
    shared["Merge base (before)"] --> mainTip["main"]
    shared --> featureTip["feature (after)"]
```

`vee diff main...feature` compares the merge base with the tip of `feature`. It excludes changes made only on `main` after the branches split. Reverse the order (`vee diff feature...main`) to review changes on `main` instead.

In `A...B`, replace `A` with the reference branch (`main`) and `B` with the branch under review (`feature`). Keep the three dots. Either side can also be a [supported revision](commands.md#compare-dependencies) such as a full commit ID.

With [`--config`](../specs/project-settings.md), vee uses settings from `HEAD` for staged changes or from the merge base for a branch review. The same settings apply to both sides. No settings apply before the first commit.

## Key terms

- A **snapshot** is the repository state before (baseline) or after (target) a change.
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
