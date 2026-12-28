# Testing strategy

Keep tests independent of network services. Use temporary Git repositories and local fixtures to verify snapshot behavior and output deterministically.

## Verification levels

| Level | Evidence |
| --- | --- |
| Unit | Dependency classification, manifest matching and diagnostic behavior for explicit inputs |
| Git integration | Real Git behavior with temporary repositories and indexes |
| CLI integration | Arguments, text and JSON output, diagnostics and exit status |

## Archive smoke test

Run `make smoke-test-archives` on Linux amd64 with Go, Git, tar, gzip, zip, unzip, sha256sum, cmp and jq. Cache the Go modules first with `make install-go-apply`. The [archive script](../utils/release/smoke-test-archives.sh) resolves HEAD once and extracts that commit with `git archive`. All six builds use this snapshot. Each archive includes README.md and LICENSE from the same commit. The check compares each extracted LICENSE byte for byte with the original. Commit local changes before testing them.

The [Test workflow](../.github/workflows/test.yml) runs the smoke test on Linux for PRs and manual runs. PR runs check the merge revision. Manual runs check the selected revision. The [Release workflow](../.github/workflows/release.yml) builds and tests the actual merge commit again before publication.

The build must produce exactly six nonempty archives for the checked-out commit. Linux and macOS use tarballs and Windows uses ZIP files, each for amd64 and arm64. The check rejects missing or unexpected names. It generates SHA-256 checksums from the expected files and checks them against the same build. This detects changes after checksum generation. It cannot establish the origin of the files.

Set `VEE_RELEASE_DIR` to a destination directory to export the six verified archives and `checksums.txt`. The destination must not already exist. The check creates it and writes exactly these seven files after all builds and checks pass.

The check tests archive integrity and reads `GOOS` and `GOARCH` from each extracted binary with `go version -m -json`. Only the Linux amd64 binary runs, outside the checkout. Expect [staged JSON](specs/staged-diff.md) with one Go upgrade, no diagnostics and exit 0. Cross-compilation and metadata checks leave runtime behavior on the other five targets untested. The check removes temporary files and never tags or publishes a release.

### Native runners

Run `make smoke-test-native` from the repository root to build and test the current working tree on your OS and architecture. With Go and Git installed, you can also run `go run -buildvcs=false -mod=readonly ./utils/release/smoke` directly, including on Windows without Make. Cache the modules first for an offline build.

To test a trusted archive instead, put it and `checksums.txt` in the same directory. Run `go run -buildvcs=false -mod=readonly ./utils/release/smoke -dir ./dist -revision <full-commit-sha>` with the directory and commit used to build the archive. The command selects the native archive and checks its SHA-256 before running it. For tarballs, it also checks that the owner can execute the archived binary. Both modes use a temporary Git repository and compare the staged upgrade with offline replay.

The [Native smoke test workflow](../.github/workflows/native-smoke-test.yml) runs every Monday at 06:00 JST, on eligible release PRs and on manual dispatch. It uses the PR merge revision or the selected branch or tag. Ordinary PRs skip these jobs. The workflow has read-only access and does not publish releases.

Linux builds all six archives once. Linux, macOS and Windows each [verify and run](../utils/release/smoke/) the archive for the runner's architecture outside the checkout. Each job checks the checksum and matches the binary’s embedded OS and architecture to the runner before starting it. It verifies the staged Go upgrade and compares offline `vee show` output with the direct comparison. Check the job summaries for the commit, archive SHA-256, compiler and targets that ran. The other targets have build and archive checks only.

Go tests run independently on all three systems. Linux also runs `go vet`. Windows skips `TestRunPreservesConfirmedReplayAndStatuses` and CLI tests that use `installGitWrapper`. These fixtures execute POSIX shell scripts directly. Linux and macOS run them.

## Release automation

Run `make test-release` for offline checks of [release preparation and publication](release.md). The tests use a fake GitHub CLI to check local PR creation, version increments, merge eligibility, stale notes, tag and release conflicts, retries and archive integrity. A maintainer approves publication by merging the release PR. Verify PR creation, artifact transfer and publication separately on GitHub.

## Cases to cover

| Area | Representative cases |
| --- | --- |
| Git snapshots | Ignore unstaged edits, honor alternate indexes, handle intent-to-add, detect snapshot changes, use the merge base, and avoid fetching missing objects. Assert that comparison leaves the worktree and index unchanged. |
| Dependency changes | Additions, removals, upgrades, downgrades and existing version-order classifications. |
| Manifest correspondence | Moves, duplicate module identities, ambiguous diagnostics, symlinks and obscured paths. Keep confirmed changes from unrelated manifests when correspondence elsewhere is ambiguous. Fail on malformed changed manifests. |
| Output | Stable JSON fields, ordering, diagnostic codes, null semantics, empty arrays and exit statuses. |

Run the full suite and static checks using the [development workflow](development.md). Use `GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off` to verify offline operation when dependencies are cached.

## Multi-pair report compatibility

[Discussion #176](https://github.com/gkzz/vee/discussions/176#discussioncomment-20647767) approved JSON v3 for expanded [root-level grouping](specs/mise-lock.md#root-level-grouping). Keep v1/v2 behavior and replay intact. The [v3 reader](https://github.com/gkzz/vee/pull/177) landed first. [Discussion #178](https://github.com/gkzz/vee/discussions/178) approved `--mise-lock-expanded`.

The [compatibility checks](https://github.com/gkzz/vee/discussions/172#discussioncomment-20646679) found a silent undercount in a v2 extension. The [reader experiment](https://github.com/gkzz/vee/discussions/170#discussioncomment-20645853) put the only update in an unknown optional field. The v2 reader reported no changes. The approved contract uses a required `misePairs` array in v3 so older readers can reject the report version.

1. Update Node in two independent mise pairs. Expect both configuration and lockfile paths and two updates. Then fail one pair. Expect the other update, a diagnostic identifying the affected paths, incomplete status, no total and exit 1.
2. Test v3 with direct JSON consumers, CI scripts and offline `vee show`. Replay archived v1 and v2 reports unchanged. Check that a future job summary could display the same confirmed changes and gaps.
3. Test identity and counting assumptions against pnpm workspaces, catalogs and shared resolutions, plus direct and indirect Go requirements and Go workspaces. Separate extraction and matching gaps from representation limits. These examples leave product scope unchanged.

The [expanded CLI tests](../internal/cli/mise_expanded_test.go) compare the writer and offline replay in both diff modes. No schema number follows from the lockfile format. The Renovate trial continues independently.

## Mise validation

| Question | Evidence | Status |
| --- | --- | --- |
| Does the CLI follow the [matching rules](specs/mise-lock.md)? | [Synthetic matches](../internal/diff/mise_lock_test.go) and [temporary Git repositories](../internal/cli/mise_lock_test.go) | Includes a lock-only change from 22.13.0 to 22.14.0 with request `22`. |
| Does it handle real files? | Historical comparisons below | Limited to the listed paths and snapshots. |
| Does it help reviewers? | Live Renovate reviews | Pending. Record missed, extra and duplicate updates, diagnostics, time spent, replay consistency and direct JSON use. |
| Do the results extend to other workflows? | Independent public repositories | Pending. Check layout, pins, options and update policy before comparing results. |

[Discussion #163](https://github.com/gkzz/vee/discussions/163) requires a real lock-only Renovate PR before declaring the trial successful. None of these replays meets that condition. [dotfiles #89](https://github.com/gkzz/dotfiles/pull/89) disabled scheduled lock maintenance. Keep the existing pins and release policy during validation.

### Renovate trial in vee

The [non-blocking trial](../.github/workflows/test.yml) runs only on same-repository Renovate PRs. It builds vee from the base commit, runs `vee diff "$range" --mise-min-version --mise-lock --json` and replays the saved report with `vee show`.

The [local composite action](../.github/actions/vee-diff/action.yml) runs on Linux. The workflow supplies a trusted binary, both commit IDs and `mise-min-version` and `mise-lock`. The caller controls checkout, permissions, triggers and failure policy.

### Selecting mise lockfiles

Use `mise-lock: true` for the fixed pair. To include the root pair, replace that input with `mise-lock-expanded: true`. To check more pairs, list repository-relative directories one per line under `with`. Use a vee build that supports [directory selection](specs/mise-lock.md).

```yaml
with:
  mise-lock-expanded: 'true'
  mise-lock-dirs: |
    .config/flutter
    apps/web
```

Set `mise-task-tools: 'true'` to include task tool versions. Use a CLI that supports [JSON v5](specs/mise-task-tools.md#json-v5) for both comparison and replay. The input defaults to `false`.

Omit `mise-lock-dirs` to check only the fixed and root pairs in expanded mode. The action preserves spaces within each line and rejects empty lines.

### Choosing the vee executable

[ADR 0016](adr/0016-vee-diff-action.md) allows callers to choose the executable and comparison range independently. Both modes work with `contents: read` alone. Neither requires a personal access token or GitHub App credentials.

| Invocation | Source of the executable |
| --- | --- |
| Explicit `vee-path` | The caller supplies an absolute path to a trusted executable file. Invalid paths fail before comparison. |
| Local action without `vee-path` | The action builds from the checkout containing `./.github/actions/vee-diff`. Check out a trusted base revision before invoking the local action. |
| External action without `vee-path` | The action builds from the vee repository that the runner fetched for the action. Pin that revision to a reviewed commit. |

Keep the action code itself trusted in every mode. Never load a local action from an untrusted PR checkout. Module and package checks catch layout errors but cannot establish trust.

The Renovate workflow supplies both `vee-path` and a trusted [Go runner](../internal/adapter/github/cmd/runner) through `VEE_ACTION_RUNNER`. The action never builds Go code when the caller supplies `vee-path`. Callers with only the vee binary use the [Bash compatibility path](../.github/actions/vee-diff/prebuilt.sh). The runner still needs to resolve the action itself. The composite declares no nested actions. These checks do not measure runner network traffic.

For a source build, put a compatible Go toolchain on PATH. The action disables automatic toolchain selection and ignores Go workspaces. It sets `GOOS` and `GOARCH` to the host platform and overrides both environment and saved `GOFLAGS` with `-mod=readonly`. Go still uses configured proxies and module caches. A cold module cache can require network access. The action builds the runner and CLI in temporary directories and removes them on exit.

### Choosing the comparison range

Supply both `base-sha` and `head-sha` or omit both on a `pull_request` event to use its base and head. Explicit inputs take precedence over event values. Other events require both inputs. A single SHA or missing event endpoints fail before comparison. Fetch both commits and enough history for a unique merge base. The action does not perform a checkout.

The action exposes the raw exit codes as `diff-status` and `show-status`. [`vee show`](specs/show.md#output-and-acceptance-checks) exits 1 after displaying a valid incomplete report. It also exits 1 on invalid input or a write error. When both codes are 1, callers cannot tell whether replay succeeded. Do not infer report validity or completeness from exit codes alone.

If the Git summary or CLI build fails, both commands report `skipped`. An empty comparison still produces JSON. Missing or empty output skips replay, sets `show-status` to `skipped` and fails the action. A failed command also fails the action, even when replay succeeds.

### External job summaries

For source builds, add `job-summary: 'true'` under `with`. The trusted Go runner includes the [summary formatter](specs/internal/adapter/github/README.md#external-job-summaries). It appends the replay to the job summary, including selected directories and any confirmed updates. Without a writer or this option, the report stays in the log.

For a prebuilt `vee-path` without the Go runner, set `VEE_GITHUB_SUMMARY` in the step environment to the absolute path of a trusted executable. The caller must verify its origin. The action checks for an absolute path to an executable regular file. It does not search PATH or fall back to another writer. Build [the writer](../internal/adapter/github/cmd/summary) from the same reviewed revision as the CLI. The vee workflow supplies this writer. It takes precedence over the built-in formatter.

The action calls the writer with `diff 0` on success or `diff 1` on failure. It supplies replay text on stdin, the temporary JSON path in `VEE_REVIEW_REPORT` and the check setting in `MISE_MIN_VERSION`. The Go runner caps stdin at 128 KiB plus one byte. Append Markdown to `GITHUB_STEP_SUMMARY`. Treat replay as literal text and keep diagnostics in the log.

With `job-summary: 'true'`, invalid comparison inputs and runner setup failures append a fixed notice that the comparison was skipped. Git range and CLI build failures still use the writer for missing-report guidance. An invalid `job-summary` value does not enable summaries.

A writer failure produces `Summary unavailable.` without changing the comparison result. A missing report cannot establish zero changes. The experimental pnpm action summarizes its public output separately.

For [#268](https://github.com/gkzz/vee/issues/268), check that the job summary shows the replay as literal text. An incomplete comparison must show confirmed changes and point to diagnostics in the log. If replay produces no text, the summary must flag the missing result. Keep the full log and both exit codes even when the summary is unavailable.

Run the offline adapter tests from the repository root on Linux with Bash, Git, Go, cached Go modules and PyYAML for the system Python 3 interpreter. On Ubuntu, the package is `python3-yaml`.

```sh
/usr/bin/python3 .github/actions/vee-diff/test.py
GOPROXY=off GOSUMDB=off go test -count=1 ./internal/actionrun ./internal/adapter/github/...
```

The Python tests check YAML wiring. The [Go integration tests](../internal/adapter/github/diff_action_test.go) exercise the [action entry point](../.github/actions/vee-diff/run.sh). A real build checks the module and CLI package against a separate caller workspace. A temporary Git repository and a stand-in executable exercise argument handling, report handoff, log guards and failure paths. On a hosted runner, verify expression expansion, log protection and output propagation on failure. Confirm the trial still allows other checks to pass. The live trial still requires a real lock-only PR.

For [#192](https://github.com/gkzz/vee/issues/192), verify the pinned external action on a hosted runner with only `contents: read`. Compare the same commits with a supplied binary and a source build from the same revision. Check that the reports match even when the caller has its own Go module. Verify that missing history produces a useful error and that successful replay preserves a comparison failure.

Compare the displayed changes with the PR diff. Check both `changes` and `miseLock.updates` when reading JSON v2 directly. Record the diff and replay exit codes separately, including any confirmed updates in incomplete reports.

### Historical replay with format 4 support

A local build at `6b988e2` compared the full vee revisions and isolated copies of the external mise files at their original paths. Each comparison used `--mise-lock --json` with and without `--mise-min-version`. Staged and revision JSON matched byte for byte. Each report had `schemaVersion: 2` and `complete: true`. Offline `vee show` reproduced the revision text, diagnostics and exit status 0.

| PR and snapshots | Expected from the diff | Observed |
| --- | --- | --- |
| [vee #9](https://github.com/gkzz/vee/pull/9/files) · `4e1e232` to `29ade84` | Go added to the config and lockfile | One added requirement at 1.26.0, no duplicate group |
| [vee #25](https://github.com/gkzz/vee/pull/25/files) · `0017da6` to `e2d35d4` | Only `min_version` changed in the config | No update without the extra flag. With it, one change from 2026.11.12 to 2026.11.14. |
| [maestro-playground #18](https://github.com/gkzz/maestro-playground/pull/18/files) · `2fe2e48` to `f4f78b6` | Request and format 1 lock changed together | One Maestro group from `cli-2.8.0` to `cli-2.11.0`. Ordering was `unknown`. |
| [dotfiles #118](https://github.com/gkzz/dotfiles/pull/118/files) · `c941f78` to `798d03c` | Codex pin and root lock changed together | One request from 0.172.0 to 0.175.0. No group. |
| [dotfiles #121](https://github.com/gkzz/dotfiles/pull/121/files) · `26289aa` to `349b16f` | CLI requirement changed, root lock unchanged | Only the extra flag showed 2026.11.14 to 2026.12.1. |

The first three examples use `.config/mise/config.toml` and `.config/mise/mise.lock`. Both dotfiles examples use root `mise.toml` and `mise.lock`. Their lock status was `unavailable` because grouping covers only the fixed pair. These checks exclude CI and local CLI distribution, including the checksums in `mise.env`.

Without `--mise-lock`, JSON v1 for both vee examples matched the output of `0acf2a2` with and without `--mise-min-version`. For Maestro, reading only `changes` would miss the update in `miseLock.updates`.

## npm comparison trials

For [Discussion #117](https://github.com/gkzz/vee/discussions/117), a local Linux amd64 build used Go 1.26.0 and Git 2.56.1. Temporary repositories replayed the relevant files from dotfiles PRs. Staged and revision comparisons produced matching text and JSON reports. Each exited 0 with a complete comparison.

| PR | Base and head | Result |
| --- | --- | --- |
| [dotfiles #100](https://github.com/gkzz/dotfiles/pull/100/files) | `79466bb` to `fba0591` | One textlint upgrade from 15.8.0 to 16.1.4 |
| [dotfiles #103](https://github.com/gkzz/dotfiles/pull/103/files) | `a33602f` to `d0b9eb7` | One textlint-rule-preset-ja-technical-writing upgrade from 12.0.2 to 12.1.0 |
| [dotfiles #104](https://github.com/gkzz/dotfiles/pull/104/files) | `79466bb` to `dcdbff6` | No declaration changes. The pnpm override did not change `package.json`. |

A separate clone of vee at `29b7911` simulated the textlint update from [Dashboard #8](https://github.com/gkzz/vee/issues/8). Both modes reported the same upgrade in `devDependencies`. The [live trial on #191](https://github.com/gkzz/vee/actions/runs/51371734588/job/158718125173) later reported the same textlint upgrade.

## Renovate mise comparison trial

A local build of vee at `0acf2a2` replayed [Renovate PR #25](https://github.com/gkzz/vee/pull/25/files) from `0017da6` to `e2d35d4`. The PR changed `min_version` and the setup action. The unchanged `.config/mise/mise.lock` used format 4. For each option set, staged and revision comparisons produced identical JSON. Reading each saved report with `vee show` returned the same exit status as `vee diff`.

| Options in addition to `--json` | `schemaVersion` | `complete` | Confirmed changes | Exit status |
| --- | --- | --- | --- | ---: |
| None | 1 | `true` | None | 0 |
| `--mise-min-version` | 1 | `true` | `minimum:mise` from 2026.11.12 to 2026.11.14 | 0 |
| `--mise-lock` | 2 | `false` | None | 1 |
| `--mise-min-version --mise-lock` | 2 | `false` | `minimum:mise` from 2026.11.12 to 2026.11.14 | 1 |

Both reports with `--mise-lock` included the `miseLockIncomplete` diagnostic. The config change triggered a check of the paired lockfile, and this build supported only format 1.

These results provide a baseline for format 4 support and the Renovate trial described in [Discussion #163](https://github.com/gkzz/vee/discussions/163).

PR #25 changed `min_version`, the CI pin and distribution checksums. It left tool requests and locked versions unchanged. This replay cannot verify request matching, lock-only detection, joint update counts, ambiguous matches or artifact option matching.

## PR labeler

[ADR 0018](adr/0018-release-labels.md) separates automatic classification from release inclusion. Before rollout, create the `release: exclude` label and check that the category labels exist. Record a UTC activation instant in [#115](https://github.com/gkzz/vee/issues/115) and set the repository variable `PR_LABELER_ACTIVE_FROM` to that value in `YYYY-MM-DDTHH:mm:ssZ` format. Leave it unset to disable writes. Keep the original instant when resuming.

The trigger runs on PR creation, reopening and pushes. The writer checks the trigger and one current same-repository PR. A PR created at the activation instant qualifies. An older PR stays outside automation. The writer uses the branch name alone.

| Branch prefix | Category |
| --- | --- |
| `renovate/`, `chore/deps/`, `build/deps/` | Dependencies |
| `feat/`, `feature/` | Feature |
| `fix/` | Bug |
| `docs/` | Documentation |
| `refactor/` | Refactoring |
| `test/` | Testing |
| `ci/` | CI |
| Other `chore/` branches | Maintenance |

Use manual review for unmatched branches. A prefix cannot identify a mixed or sensitive change by its contents. Maintainers can set a category or apply the exclusion before the next run. Check for conflicts after concurrent edits.

Run the offline checks from the repository root with Node.js and Python with PyYAML.

```sh
node --test .github/scripts/label-pr.test.mjs
/usr/bin/python3 .github/scripts/test_label_workflows.py
```

On GitHub, verify the trigger association, the trusted checkout and the resulting labels on a new same-repository PR. Repeat the run and confirm that existing labels remain intact. Check a legacy PR and a fork for skipped writes.

## pnpm research checks

The Linux `vee-pnpm-research` job in [Test](../.github/workflows/test.yml) runs independently of documentation lint and product tests.
See [ADR 0019](adr/0019-research-checks.md) for the scope of this job.
With the locked tools available, run these steps from the repository root.

```sh
mise exec node pnpm -- make -s -C research/pnpm install-apply
mise exec go -- make -s -C research/pnpm/summary deps
GOPROXY=off GOSUMDB=off mise exec node go -- make -s -C research/pnpm graph-test trial-test summary-unit-test test-action
```

The first two commands install dependencies. The last runs the regression suite offline.
The job summary shows graph traversal, Renovate policy, public summary and Action integration results. The job stops testing after a failure and marks later checks as not run. The summary step cannot change the test result.

Locally, `test` groups `graph-test` and `trial-test`. The latter includes the Go policy checks. The `summary-test` target groups `summary-unit-test` and `test-action`.
The separate Renovate observation job uses the base revision on same-repository Renovate PRs.
