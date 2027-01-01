# Testing strategy

Keep tests independent of network services. Use temporary Git repositories and local fixtures to verify snapshot behavior and output deterministically.

## Verification levels

| Level | Evidence |
| --- | --- |
| Unit | Dependency classification, manifest matching and diagnostic behavior for explicit inputs |
| Git integration | Real Git behavior with temporary repositories and indexes |
| CLI integration | Arguments, text and JSON output, diagnostics and exit status |

## Project settings regression tests

Run the [settings examples](../usage/dependency-coverage.md#project-settings-examples) against local Git snapshots with cached dependencies.

```sh
GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off go test ./internal/cli -run 'Test(ProjectSettingsExamplesAndScopeChanges|SettingsBaseline|SettingsReadFailure)$' -count=1
```

The [use cases](../../internal/cli/settings_examples_test.go) load the published files directly. Check the same edits before and after committing them. Compare single updates with checks off and on to distinguish edits outside the scope from unchanged inputs. The [baseline tests](../../internal/cli/settings_test.go) also check invalid candidates and failures that produce no report.

## Required CI checks

The [Test workflow](../../.github/workflows/test.yml) runs `Go checks (ubuntu-latest)` and `Archive smoke test` in parallel on pull requests. The main branch ruleset requires both jobs directly, alongside `lint`. Pushes to main skip the archive job. Manual runs include both jobs and can add `Go checks (macos-latest)` with `include_macos`.

GitHub can [accept a skipped job as a successful check](https://docs.github.com/en/pull-requests/how-tos/merge-and-close-pull-requests/troubleshooting-required-status-checks#handling-skipped-but-required-checks). No separate job rejects unexpected skips. Run `/usr/bin/python3 .github/scripts/test_ci_workflow.py` to check the triggers, runner matrix, setup order and required commands. On a PR, confirm that both jobs ran and passed.

## Archive smoke test

Run `make smoke-test-archives` on Linux amd64 with Go, Git, tar, gzip, zip, unzip, sha256sum, cmp and jq. Cache the Go modules first with `make install-go-apply`. The [archive script](../../utils/release/smoke-test-archives.sh) resolves HEAD once and extracts that commit with `git archive`. All six builds use this snapshot. Each archive includes README.md and LICENSE from the same commit. The check compares each extracted LICENSE byte for byte with the original. Commit local changes before testing them.

The [Test workflow](../../.github/workflows/test.yml) runs the smoke test on Linux for PRs and manual runs. PR runs check the merge revision. Manual runs check the selected revision. The [Release workflow](../../.github/workflows/release.yml) builds and tests the actual merge commit again before publication.

The build must produce exactly six nonempty archives for the checked-out commit. Linux and macOS use tarballs and Windows uses ZIP files, each for amd64 and arm64. The check rejects missing or unexpected names. It generates SHA-256 checksums from the expected files and checks them against the same build. This detects changes after checksum generation. It cannot establish the origin of the files.

Set `VEE_RELEASE_DIR` to a destination directory to export the six verified archives and `checksums.txt`. The destination must not already exist. The check creates it and writes exactly these seven files after all builds and checks pass.

The check tests archive integrity and reads `GOOS` and `GOARCH` from each extracted binary with `go version -m -json`. Only the Linux amd64 binary runs, outside the checkout. Expect [staged JSON](../specs/staged-diff.md) with one Go upgrade, no diagnostics and exit 0. Cross-compilation and metadata checks leave runtime behavior on the other five targets untested. The check removes temporary files and never tags or publishes a release.

### Native runners

Run `make smoke-test-native` from the repository root to build and test the current working tree on your OS and architecture. With Go and Git installed, you can also run `go run -buildvcs=false -mod=readonly ./utils/release/smoke` directly, including on Windows without Make. Cache the modules first for an offline build.

To test a trusted archive instead, put it and `checksums.txt` in the same directory. Run `go run -buildvcs=false -mod=readonly ./utils/release/smoke -dir ./dist -revision <full-commit-sha>` with the directory and commit used to build the archive. The command selects the native archive and checks its SHA-256 before running it. For tarballs, it also checks that the owner can execute the archived binary. Both modes use a temporary Git repository and compare the staged upgrade with offline replay.

The [Native smoke test workflow](../../.github/workflows/native-smoke-test.yml) runs every Monday at 06:00 JST, on eligible release PRs and on manual dispatch. It uses the PR merge revision or the selected branch or tag. Ordinary PRs skip these jobs. The workflow has read-only access and does not publish releases.

Linux builds all six archives once. Linux, macOS and Windows each [verify and run](../../utils/release/smoke) the archive for the runner's architecture outside the checkout. Each job checks the checksum and matches the binary’s embedded OS and architecture to the runner before starting it. It verifies the staged Go upgrade and compares offline `vee show` output with the direct comparison. Check the job summaries for the commit, archive SHA-256, compiler and targets that ran. The other targets have build and archive checks only.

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

Run the full suite and static checks using the [development workflow](README.md). Use `GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off` to verify offline operation when dependencies are cached.

## Multi-pair report compatibility

[Discussion #176](https://github.com/gkzz/vee/discussions/176#discussioncomment-20647767) approved JSON v3 for expanded [root-level grouping](../specs/mise-lock.md#root-level-grouping). Keep v1/v2 behavior and replay intact. The [v3 reader](https://github.com/gkzz/vee/pull/177) landed first. [Discussion #178](https://github.com/gkzz/vee/discussions/178) approved `--mise-lock-expanded`.

The [compatibility checks](https://github.com/gkzz/vee/discussions/172#discussioncomment-20646679) found a silent undercount in a v2 extension. The [reader experiment](https://github.com/gkzz/vee/discussions/170#discussioncomment-20645853) put the only update in an unknown optional field. The v2 reader reported no changes. The approved contract uses a required `misePairs` array in v3 so older readers can reject the report version.

1. Update Node in two independent mise pairs. Expect both configuration and lockfile paths and two updates. Then fail one pair. Expect the other update, a diagnostic identifying the affected paths, incomplete status, no total and exit 1.
2. Test v3 with direct JSON consumers, CI scripts and offline `vee show`. Replay archived v1 and v2 reports unchanged. Check that a future job summary could display the same confirmed changes and gaps.
3. Test identity and counting assumptions against pnpm workspaces, catalogs and shared resolutions, plus direct and indirect Go requirements and Go workspaces. Separate extraction and matching gaps from representation limits. These examples leave product scope unchanged.

The [expanded CLI tests](../../internal/cli/mise_expanded_test.go) compare the writer and offline replay in both diff modes. No schema number follows from the lockfile format. The Renovate trial continues independently.

## Mise validation

| Question | Evidence | Status |
| --- | --- | --- |
| Does the CLI follow the [matching rules](../specs/mise-lock.md)? | [Synthetic matches](../../internal/diff/mise_lock_test.go) and [temporary Git repositories](../../internal/cli/mise_lock_test.go) | Includes a lock-only change from 22.13.0 to 22.14.0 with request `22`. |
| Does it handle real files? | Historical comparisons below | Limited to the listed paths and snapshots. |
| Does it help reviewers? | Live Renovate reviews | Pending. Record missed, extra and duplicate updates, diagnostics, time spent, replay consistency and direct JSON use. |
| Do the results extend to other workflows? | Independent public repositories | Pending. Check layout, pins, options and update policy before comparing results. |

[Discussion #163](https://github.com/gkzz/vee/discussions/163) requires a real lock-only Renovate PR before declaring the trial successful. The historical replays below do not qualify. The [roadmap](roadmap.md#v010-release-review) records the accepted live trial. [dotfiles #89](https://github.com/gkzz/dotfiles/pull/89) disabled scheduled lock maintenance. Keep the existing pins and release policy during validation.

On PRs, the [Test workflow](../../.github/workflows/test.yml) runs the [settings check](../specs/project-settings.md#check-a-proposed-settings-file) on the proposed merge commit. The repository's [settings](../../.veerc.json) enable `min_version` and expanded lock checks. The Renovate trial uses a narrower lock scope.

### Renovate trial in vee

The [non-blocking trial](../../.github/workflows/test.yml) runs only on same-repository Renovate PRs. It checks out the base revision with full history and `persist-credentials: false`, builds vee and the runner from that trusted base, then replays the saved comparison report. The job enables `--mise-min-version` and the fixed lock pair, and uses `continue-on-error: true` during the trial.

<a name="selecting-mise-lockfiles"></a>
<a name="choosing-the-vee-executable"></a>
<a name="choosing-the-comparison-range"></a>
<a name="external-job-summaries"></a>

For [mise checks](../usage/github-actions.md#selecting-mise-checks), [executables](../usage/github-actions.md#choosing-the-vee-executable), [ranges](../usage/github-actions.md#comparison-range) and [summaries](../usage/github-actions.md#results-and-job-summaries), see the Action guide.

### Composite Action verification

Run the offline adapter checks on Linux with Bash, Git, Go, cached Go modules and PyYAML for system Python 3. The Python tests check workflow wiring. The Go integration tests exercise the action entry point with temporary repositories and stand-in executables.

```sh
/usr/bin/python3 .github/actions/vee-diff/test.py
GOPROXY=off GOSUMDB=off go test -count=1 ./internal/actionrun ./internal/adapter/github/...
```

For [#268](https://github.com/gkzz/vee/issues/268), check that the summary preserves literal text and confirmed changes, points to diagnostics and flags missing output. Check both statuses and the full log even if summary writing fails.

For [#192](https://github.com/gkzz/vee/issues/192), use only `contents: read` and a caller with its own Go module. On a hosted runner, verify expression expansion, log protection, output propagation on failure and that the comparison uses the selected commits. Compare the pinned external action with a supplied binary and source build from the same revision. Check missing history and confirm that successful replay preserves a comparison failure. Keep this verification separate from the same-repository Renovate trial, which remains non-blocking.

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

The Linux `vee-pnpm-research` job in [Test](../../.github/workflows/test.yml) runs independently of documentation lint and product tests.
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
