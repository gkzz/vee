<a name="what-a-comparison-establishes"></a>

# How vee compares dependencies

vee checks [Go](../specs/staged-diff.md), [npm](../specs/package-json.md) and [mise](../specs/mise.md) dependencies offline using local Git data.

<a name="what-vee-compares"></a>

## Choose what to compare

Replace the example branch names `main` and `feature` with your own.

| Comparison | Before committing | When reviewing a pull request |
| --- | --- | --- |
| Command | `vee diff --staged` | `vee diff main...feature` |
| Before | Current commit | Where `feature` and `main` diverged |
| After | Changes staged with `git add` | Latest commit on `feature` |

**Before committing**, [try staging a change](getting-started.md#run-your-first-comparison) with `git add package.json`. vee compares the current commit (`HEAD`) with the staged content (Git index). It ignores unstaged edits, including later edits to the same file. Before the first commit, vee starts from an empty state.

**For a pull request**, vee ignores staged and unstaged edits. You need both branches and enough local history to find a unique best common ancestor (the merge base). In this example, each branch has one new commit.

```mermaid
flowchart LR
    shared["Merge base (before)"] --> mainTip["main"]
    shared --> featureTip["feature (after)"]
```

`vee diff main...feature` compares the merge base with the tip of `feature`. It excludes changes made only on `main` after the branches split. Reverse the order (`vee diff feature...main`) to review changes on `main` instead.

With [`--config`](../specs/project-settings.md), vee uses settings from `HEAD` for staged changes or from the merge base for a branch review. The same settings apply to both sides, even if you edit `.veerc.json`. Before the first commit, `--config` uses defaults. To require a file, use `--config-path .config/vee/config.json` instead. This fails if the baseline lacks that file. The path starts at the repository root and does not limit which files vee compares.

## Key terms

- A **manifest** is a dependency file such as `go.mod` or `package.json`. A **declaration** is one dependency entry in the file.
- A **dependency change** shows an entry before and after the change. A missing value indicates an addition or removal.
- A **grouped update** pairs a tool’s requested version in a mise configuration with its locked version in the [matching lockfile](../specs/mise-lock.md). vee counts it once per pair and leaves it out of the individual changes.

## Matching and version ordering

For each pair of files, vee first matches entries by name and type. If an entry moves between Go declaration types or npm sections and the match is unique, vee can report one change even when the value stays the same.

Go uses semantic version ordering. For npm and mise, vee orders exact numeric `x.y.z` versions. Other distinct requests, including ranges and aliases, have unknown ordering.

## Completeness

A complete report covers only the checks you enabled in the selected directories. Changes to [unsupported files](dependency-coverage.md#coverage-limits) can still yield `No dependency changes.`

A [diagnostic](diagnostics.md) explains what vee could not compare. An [incomplete report](outputs.md#incomplete-reports) can still show confirmed changes.

## What vee does not compare

vee reports changes to dependency entries. It cannot tell you which versions a build selects or whether a change is safe to commit.

- It does not scan for vulnerabilities, query external services or read release metadata.
- It does not run package managers, resolve dependency graphs or npm ranges, or check for available updates.
- It reads lockfiles only for the [supported mise pairs](../specs/mise-lock.md) you enable.
- It does not run policy engines or plugins.

## Related specifications and design decisions

See the [comparison specifications](../specs/README.md) for supported entries. The [roadmap](../development/roadmap.md) covers planned report output. [Discussion #124](https://github.com/gkzz/vee/discussions/124) records the earlier deferral.

See [ADR 0010](../development/adr/0010-deterministic-dependency-diffs.md) for product scope, [ADR 0011](../development/adr/0011-package-json.md) for npm and [ADR 0013](../development/adr/0013-mise.md) for mise.
