# Offline pnpm review experiment

[Discussion #215](https://github.com/gkzz/vee/discussions/215) asks whether a lockfile diff changes a review decision. This directory is disposable. Its report is private to the experiment. Do not pass it to vee show.
See the [migration baseline](testdata/traversal/README.md) for shared fixtures and pinned replay inputs.
See the [two-document evaluation](testdata/documents/README.md) for the limits of root lockfile comparisons.

## Run from the vee root

This directory contains the [prototype](diff.mjs), [fixtures](fixtures.mjs), [calibration script](known.sh) and [Makefile](Makefile). The fixtures run without a dotfiles checkout. The historical comparisons require a local clone of `gkzz/dotfiles` with the commits listed in the calibration script.

Use the repository’s pinned Node.js, pnpm and Go versions with Git, Bash, make, jq and cmp.
The public summary and private tools share the [Go parser and traversal](summary/internal/graph/graph.go). The private build also reads history. JavaScript formats private paths and uses node-semver and json5. The offline tests check fixed expectations. Only the [migration replay](testdata/traversal/README.md#migration-parity) loads the historical JavaScript walker from Git. See [ADR 0020](../../docs/development/adr/0020-pnpm-traversal.md) for the shared traversal and [ADR 0021](../../docs/development/adr/0021-pnpm-graph-package.md) for the package boundary.
Run the install step once and repeat it when the [research lockfile](pnpm-lock.yaml) changes.
It may download packages. It uses only the [research manifest](package.json) and its frozen lockfile.
It refuses a symlink at `node_modules`. The tests run offline without installing documentation dependencies or fetching history.

```sh
mise exec node pnpm -- make -s -C research/pnpm install-apply
mise exec go -- make -s -C research/pnpm/summary deps
mise exec node go -- make -s -C research/pnpm test
repo="$PWD/../dotfiles"
base=f044e3a48dacce73838e2abc946fd098b759ca02
for head in \
  21d811772407831e4e4f536a4be9ac4eb99a1dfd \
  012ca93a462ddae9c872b36f9f20d56ed89e758f \
  63940c7455ae043362179df977761238dc2c3ea4; do
  for stage in 3a 3b 4; do
    make -s -C research/pnpm compare REPO="$repo" BASE="$base" HEAD_SHA="$head" STAGE="$stage"
  done
done
```

To save all nine outputs and compare each with a second run, use a fresh directory. The script uses full commit IDs and checks key paths against the known examples. It does not treat historical counts as ground truth.

```sh
mkdir -p research/pnpm/results/calibration
out=$(mktemp -d "$PWD/research/pnpm/results/calibration/run.XXXXXXXX")
git rev-parse --verify HEAD > "$out/prototype-commit"
cp research/pnpm/pnpm-lock.yaml "$out/research-pnpm-lock.yaml"
make -s -C research/pnpm known REPO="$PWD/../dotfiles" OUT="$out/results"
jq '.transitive[] | select(.name=="minimatch")' "$out/results/100.json"
```

Git ignores `research/pnpm/results/`. The script saves only the reports. Keep the input lockfiles, their SHA-256 hashes and the prototype commit alongside each run so you can check the same inputs after a PR rebase. Back up this directory separately.

### Verify the research dependencies

For [#222](https://github.com/gkzz/vee/issues/222), keep the prototype commit and the exact bytes of [the research lockfile](pnpm-lock.yaml) with each trial.
After any lockfile change, repeat the frozen install before collecting results.
The private JSON reports from `impact`, `policy` and stage 4 contain `researchLockfileSha256`.
Stages 3a and 3b show the same digest in text. The digest identifies the file beside the prototype.
The reviewed repository supplies a separate root lockfile at each input commit.

From the vee root, use the run directory from the calibration example above.
In a new shell, set `out` to that directory first. Compare the two hashes below.
The saved copy includes any uncommitted changes at the start of the run.
The file `prototype-commit` identifies the Git revision of the prototype.

```sh
sha256sum "${out:?Set out to the run directory}/research-pnpm-lock.yaml"
jq -r '.researchLockfileSha256 // "unknown"' "$out/results/100.json"
```

Record **unknown** for historical results without this evidence, including the #218 baseline.
Never fill in a missing value from a later checkout. The Go observation job does not use the Node.js dependencies.

### Review stages

For a new review, select the PR before inspecting results. Pin both commits and use a fresh reviewer session. Save each answer before sharing the next stage.

1. Share the PR title and description.
2. Share current vee output for the same range.
3. Share STAGE=3a for direct changes and transitive counts. Save the answer before revealing downgrade names and versions in STAGE=3b. If the outputs match, record that 3b added no information.
4. Share STAGE=4 JSON. Record whether the reviewer needed a separate lockfile parser.
5. Verify against Git, settings and CI evidence separately.

When a cycle returns to a direct dependency, the same downgrade can appear as both direct and transitive. For example, changing `A@2 → B → A@2` to `A@1 → B → A@1` reveals the downgrade of A in 3a. Record that overlap. When assessing whether names and versions changed the review, count only transitions first revealed in 3b. If all downgrades overlap, mark that question as not applicable and keep the trial for other observations.

Stages 3a and 3b omit path totals and notices about added or removed paths. Both stages still show direct dependency changes and report coverage gaps with their reasons. These trials cannot measure the value of path-change notices.

Keep raw outputs local. Record concrete decisions, useful follow-ups, misses, unnecessary work and exclusions. Check whether hidden upgrades would have changed the review. Distinguish tracing a version change from discovering a change through added or removed paths. Start the one-month window with the first new trial.

## Reading the report

Git resolves one merge base and reads the root pnpm-lock.yaml there and at the head. Use a repository with complete local history. Missing blobs or revisions stop the command with an error. Git protocols and lazy fetching are disabled.

Only one YAML document, format 9.0 and one importer are supported. Follow dependencies, devDependencies and optionalDependencies as recorded. Package names and exact snapshot keys establish identity. Match ordered names under the same importer. Allow parent version changes. Skip subtrees below conflicting references, changed peer contexts, aliases and missing snapshots. Equal SemVer precedence with different strings gives an unknown direction.

Count unique transitive name and version transitions. Added and removed counts include direct paths and descendant paths. These are not package counts. The same snapshot can appear on many paths. A cycle stop counts once per attempted revisit on each side. Stop at depth 100 and reject inputs over 50,000 traversed edges per side. Git output is limited to 16 MiB per command.

Compare the edge that revisits a snapshot on the current path and stop expanding there. JSON records these paths in `cycles`. A matched cycle returning to the same ancestor position on both sides leaves coverage intact. If matched paths close at different ancestors or only one closes, report a gap and skip descendants. An edge absent from the other graph counts as a path addition or removal when its absence is confirmed.

Partial reports include confirmed observations. Inspect unsupported, ambiguous and unvisited in JSON. A zero count applies only to observed paths. Unsupported documents exit with code 2. The experiment excludes package metadata, declaration-only changes, override matching, platform filtering and security analysis.

## Calibration on December 25, 2026

The table below records the [#218 baseline](https://github.com/gkzz/vee/pull/218). Rerunning the same inputs with closing edges included preserved all transitions and path changes. Each report now has status `compared`, eight cycles per side and no unsupported or ambiguous paths.

The three pinned dotfiles heads in `known.sh` share merge base `f044e3a`. Each stage produced identical bytes on two runs. The original #218 calibration passed 12 comparison fixtures, including the five cases in [#215](https://github.com/gkzz/vee/discussions/215). The current suite in `fixtures.mjs` adds checks for cycle handling and staged text output.

| PR | Head | Direct changes | Transitive upgrades | Transitive downgrades | Removed paths |
| --- | --- | ---: | ---: | ---: | ---: |
| [100](https://github.com/gkzz/dotfiles/pull/100) | 21d8117 | 1 | 20 | 3 | 362 |
| [101](https://github.com/gkzz/dotfiles/pull/101) | 012ca93 | 0 | 1 | 0 | 0 |
| [104](https://github.com/gkzz/dotfiles/pull/104) | 63940c7 | 0 | 5 | 0 | 3 |

The counts agree with #215. All three baseline reports were partial. Each recorded 16 cycle stops across both snapshots, zero unvisited snapshots and no added or ambiguous paths. A removed path can share its last package with other paths.

- In #100, textlint moved from 15.8.0 to 16.1.4. Its glob dependency fell from 14.0.6 to 13.0.7. Under glob, minimatch fell from 11.0.10 to 10.2.6 and path-scurry from 3.0.0 to 2.0.2. Git confirmed those three paths. We did not independently verify every removed path.
- In #101, only glob changed, from 14.0.6 to 14.0.9 under textlint.
- In #104, glob rose from 14.0.6 to 15.0.3. The [workspace settings](https://github.com/gkzz/dotfiles/blob/63940c7455ae043362179df977761238dc2c3ea4/pnpm-workspace.yaml) still targeted `glob@14>minimatch`. That selector no longer covered this path. Stages 3a and 3b showed the same counts. Stage 4 exposed the major upgrade. Checking the selector required a separate file.

These historical checks do not measure review usefulness. The open dotfiles PRs had moved to other heads. We excluded those repeats and [vee #191](https://github.com/gkzz/vee/pull/191), which predates the plan, from the prospective sample. The first new trial and the one-month review date remain open.

## Dependency policy trials

[Decision #221](https://github.com/gkzz/vee/discussions/221#discussioncomment-20754808)
and [issue #222](https://github.com/gkzz/vee/issues/222) cover a separate experiment.
Install the research dependencies first.
From the repository root, use a local checkout and a pre-update commit.

```sh
make -s -C research/pnpm impact REPO="$repo" BASE="$base"
```

Phase 1 reports resolved paths and simple package or parent-range override
matches from the lockfile. A parent name alone also matches prereleases.
Only an explicit parent range triggers a version check. In
`tool@>=1.0.0>lib`, the final `>` separates the parent from the child.
A matching selector does not prove that an
override changed the resolution. Check the paths again after the update.
The target emits private JSON. Never pass this report to vee show.

Record a manual review first (A). Save graph evidence (B), then repeat
with `HISTORY=1` (C). The trial compares resolved version sets for each
package reachable at BASE and raw lockfile overrides across up to 20
first-parent lockfile changes. A path change can leave a version set
unchanged and go undetected.

`coverage.unsupportedOverrides` lists selectors or targets the trial
cannot match. They do not block version history for complete graphs.
`history.boundaries` records root commits and lockfile additions without
inventing a previous state. Check `history.gaps` for shallow history,
the commit limit and missing or unsupported snapshots. Interpret the
evidence yourself. Missing evidence cannot establish that a package
has never caused problems.

Record decisions, reasons, time, false positives and extra work before
revealing outcomes. Separate known calibration from fresh trials.

### Phase 2 — Local Renovate rules

Go 1.26 evaluates local Renovate rules and compares the two configurations.
Node.js reads JSON5 and supplies the same dependency graph and optional
Git history as Phase 1. The evaluator runs offline and reads JSON on stdin.
The trial rejects unpaired surrogates in keys and strings sent to Go.
The trial rejects non-finite numbers in package rules to avoid converting
them to null. The evaluator output must fit within 64 MiB.

Review the two local files
manually (A), then run B and repeat with `HISTORY=1` for C.

```sh
make -s -C research/pnpm policy REPO="$repo" BASE="$base" BEFORE=/tmp/current.json5 AFTER=/tmp/proposed.json5
```

The prototype compares explicit local rules against the same fixed
snapshot of direct npm dependencies for major, minor and patch updates.
It accepts positive lists of exact names only. Package names and
dependency types use case-insensitive matching, including scoped names.
See Renovate's [package name](https://docs.renovatebot.com/configuration-options/#matchpackagenames)
and [dependency type](https://docs.renovatebot.com/configuration-options/#matchdeptypes)
rules. Use exact manager and update type identifiers. Glob patterns,
negation and regular expressions fall outside this experiment.

Later matching rules take precedence for each explicit setting.
Each row compares automerge, dashboard approval and grouping in that order.

- `changed` lists differences between two known effective values.
- `localChanged` compares explicit supported values in `local`, including
  additions and removals. Missing differs from both `false` and `null`.
- `indeterminate` lists fields with an unknown value on either side.
  Subtract its length from three to count comparable fields per row.

An unknown value carries reasons, for example
`{"unknown":["unresolved presets"]}`. A literal group name of `"unknown"`
remains a string. Missing settings have no assumed defaults. An unresolved
preset or a potentially applicable unsupported option can obscure all
three effective values. Check the row and the report's `gaps` for details.
Even with no direct dependencies, `gaps` lists unresolved presets and unsupported top-level options.
Actual Renovate behavior can depend on information outside this snapshot.

For example, changing local automerge from false to true with an
unresolved preset yields these comparison fields.

```json
{
  "changed": [],
  "localChanged": ["automerge"],
  "indeterminate": ["automerge", "dependencyDashboardApproval", "groupName"]
}
```

History supplies context without changing any policy rows.

Omitting `packageRules` or a dependency section means it has no entries.
The trial rejects explicit `null` for either field or the importer itself,
even when the snapshot has no direct dependencies.

## Experimental CI summary

The non-blocking `vee-pnpm-experimental` job checks [selected package roots](../../docs/specs/pnpm-roots.md)
on same-repository Renovate PRs. The regular vee job still compares
`package.json` declarations.

The summary reports whether `package.json` or `pnpm-lock.yaml` changed in
selected locations, separately from dependency graph coverage. Complete
coverage means all reachable dependency paths in scope were compared. Partial
or unavailable coverage tells reviewers to inspect the Git diff. Identical
files can still have unavailable coverage. The public command exits 2 for
unavailable coverage. The Action treats a completed report with unavailable
coverage as a successful run. Setup and execution errors still fail the step.
The summary never prints directory names or parser errors.
Use `root-details` with the same arguments as `summary` for private JSON
with per-directory file states and gap reasons. Keep this output local.

The action runs the separate [Go module](summary/go.mod) from the trusted
action revision. Give it Go 1.26, a trusted base checkout with full
history, read-only contents and no persisted credentials. The run may
download pinned Go modules. The analyzer only reads local Git objects.
It never installs packages from the project under review. The action
suppresses comparison output until it can be passed to the shared summary
writer. Runner errors are suppressed. The job summary prints
the input and coverage findings, fixed review guidance, and optional counts.
It does not print selected directory names or parser errors.

For each pair the Go trial compares one local importer in a single pnpm 9.0 document per
revision. It follows exact snapshot keys, checks peer contexts and cycle
boundaries, and limits each side to 50,000 edges and 100 levels. It rejects YAML aliases,
empty documents, duplicate keys, symlinks and blobs over 16 MiB. Missing
snapshots and conflicting references leave gaps. A path present on only one
side makes the comparison partial. Counts still cover matched paths.
An unchanged file can still have partial coverage. Missing files cannot
establish zero changes.
Keep `show-counts` off during the blind trials in #215. Setting it to
`'true'` adds direct and transitive version changes and transitive
downgrades on matched paths. Count a transitive change once per package
and version pair within each root. Sum those counts across roots. The summary also counts transitive changes with unknown
direction when either version is invalid or both have equal SemVer precedence.
The summary omits zero counts for unknown direction. The local JavaScript experiments keep their
detailed paths and staged review outputs.

From the vee root, populate the Go cache once and run the offline checks.
The `summary-test` target includes `summary-unit-test` and `test-action`. On Linux, `test-action` runs the Bash step from `action.yml` with a temporary Git workspace. It checks the public summary and exit status for valid and invalid inputs.

```sh
make -s -C research/pnpm/summary deps
make -s -C research/pnpm summary-test
make -s -C research/pnpm summary REPO="$repo" BASE="$base" \
  HEAD_SHA=21d811772407831e4e4f536a4be9ac4eb99a1dfd SHOW_COUNTS=true
```
