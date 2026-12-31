# Project comparison settings

Status — **Approved** for explicit opt-in in [Discussion #185](https://github.com/gkzz/vee/discussions/185#discussioncomment-20654034) and for configuration responsibilities in [Discussion #339](https://github.com/gkzz/vee/discussions/339#discussioncomment-20877191). See [ADR 0017](../development/adr/0017-project-settings.md) for the opt-in decision.

## Configuration responsibilities

Use `.veerc.json` as the primary place to select recurring dependency checks. The CLI selects which snapshots to compare and how to display results. The CI workflow decides when to run a review.

Keep vee usable without a settings file and preserve explicit overrides for one-off reviews. Local and CI reviews should be able to share the same settings. When project settings can express a check, avoid adding a manager-specific CLI flag or Action input. Version the JSON report independently of the settings schema. A proposed settings change must never weaken its own review.

### Rollout

[Discussion #354](https://github.com/gkzz/vee/discussions/354#discussioncomment-20903088) approved shared settings for the CLI and Action. Start new checks in settings. Add a flag for frequent one-off reviews or an Action input for a distinct CI need.

1. Preview proposed settings against the baseline so reviewers can see which checks and dependency updates would disappear.
2. Establish compatibility, an opt-out and a migration path before enabling automatic discovery.
3. Review redundant CLI flags and Action inputs once their users can run the same checks through project settings.

## Shared configuration across commands

**Approved** in [Discussion #385](https://github.com/gkzz/vee/discussions/385#discussioncomment-20930918). Commands that use project settings share loading, validation and resolution of defaults and overrides. `vee config validate`, `vee config show`, `vee config preview` and normal comparisons are available. `vee diff --dry-run` shows the same baseline plan before content analysis.

| Command | Settings source | Expected result |
| --- | --- | --- |
| `vee config validate` | Local by default | Check settings without scanning candidate files. |
| `vee config show` | Local by default | Show effective settings after applying defaults and overrides. |
| `vee config preview` | Local by default | Show matches and possible overlaps for the proposed settings. |
| `vee diff --dry-run` | Comparison baseline when opted in | List selected files, managers and planned checks. |
| `vee diff` | Comparison baseline when opted in | Run the planned checks against both snapshots. |

### Check the shared plan and local settings

- Run `vee diff` with and without `--dry-run` on identical snapshots. Keep all other options the same. Verify that both modes select exactly the same files and, for each file, the same managers and checks.
- Commit a baseline `.veerc.json` with an empty `customManagers` array, then add a manager to the local file that matches a tracked working tree file. Verify that `vee config preview` reports the local manager's matches even while the edit remains unstaged. Confirm normal comparison results remain unchanged. Check that `vee config show` lists the manager. Run `vee diff --dry-run` and verify that the local edit leaves its plan unchanged.
- Remove the required `matchPattern` from that manager. Verify that `vee config validate` exits with status 1 and writes a diagnostic to stderr.

Existing [check selection](#check-selection) still applies. The proposal leaves `enabledManagers` and JSON Schema publication open.

## Input and selection

Choose at most one settings option before or after the comparison target.

- `--config` reads the optional root `.veerc.json`. Missing settings, including an unborn HEAD, use defaults.
- `--config-path PATH` requires a regular Git blob. Missing files fail, including on an unborn branch.
- The Action forwards a nonempty `config-path` as one literal argument. Never retry without it. An empty or omitted input skips settings.
- Without opt-in, skip lookup and validation. Help, argument errors and [show](show.md) never consult settings.

Read one file from HEAD for `--staged` or the unique merge base for `A...B`. Apply it to both snapshots. Resolve paths from the repository root regardless of file location. Reject absolute paths, parent traversal and links. Never merge settings, search parent directories or narrow the comparison to the file's directory.

### Check selection

Each key is optional. Empty objects use defaults. Under `managers`, each check accepts a boolean `enabled`. Optional checks default to off. Go requirements, npm dependencies and mise tools stay enabled.

| Key under `managers` | Equivalent option |
| --- | --- |
| `mise.minVersion` | `--mise-min-version` |
| `mise.taskTools` | `--mise-task-tools` |
| `mise.lockfile` | `--mise-lock-expanded` |
| `github-actions.step` | `--github-actions` |
| `dockerfile.baseImage` | `--dockerfile` |

`mise.lockfile.directories` accepts an array of [repository-relative directories](mise-lock.md#explicit-directories) with the lockfile check enabled. Explicit directories replace the list. Fixed mode ignores configured directories.

Until the [v6 cutover](report-scope-v6.md), workflow and Dockerfile checks support text output. Fail before writing legacy JSON if either check is enabled, even for empty results.

## Precedence and examples

Explicit CLI options override project settings per feature. Use the built-in default for a feature only when neither the CLI nor the project settings specify a value for it. An Action check input of `true` supplies its flag. Explicit and default `false` values leave settings unchanged, as does an empty directory input. Reject duplicates, assigned flag values and both lock flags with the existing usage error before Git access.

See the [project settings examples](../usage/dependency-coverage.md#project-settings-examples) for commands and report versions. With `minVersion` and `lockfile` checks disabled, `--config --mise-min-version --mise-lock-expanded` still enables both. An absent optional file or `{}` leaves the built-in defaults in effect unless flags override them.

`vee diff` reads only baseline settings. Use `vee config validate` to check a proposed local file before it reaches the baseline. Preview comparison scope with the matching flags. Disabling or deleting settings in a target cannot suppress a lock update in that comparison.

## Check a proposed settings file

Run `vee config validate` in the directory containing the proposed `.veerc.json`. It checks that one regular file, including unstaged edits, without consulting Git, scanning dependency files or running repository code. Missing files, links and files larger than 1 MiB fail validation.

The command shares the comparison parser and checks [custom manager configurations](custom-managers.md#configuration) as agreed in [Discussion #374](https://github.com/gkzz/vee/discussions/374#discussioncomment-20916893). It prints `Valid .veerc.json` on success. Invalid settings return 1 with a diagnostic on stderr. Invalid arguments return 2.

Validation checks the settings only. The current preview reads the local `.veerc.json` and lists enabled built-in checks by name. It extracts custom versions from tracked working tree files, subject to the 1 MiB file limit. It reports counts and unmatched rules. It warns when managers capture the same byte range in one file. Preview leaves comparison settings unchanged. A symlink anywhere in a selected path prevents extraction for that path. Report incomplete coverage for each affected manager and path if a link or file access error prevents extraction. Keep independent observations and overlap warnings. Skip paths deleted from the working tree.

Preview returns 0 when it displays its observations, including advisory warnings and per-file gaps. Invalid settings, repository discovery failures and output errors return 1. Invalid arguments return 2.

A comparison with nonempty `customManagers` in its baseline uses extraction in staged and revision modes with text output. JSON output fails explicitly whenever custom managers are configured, even when the comparison has no changes. An empty array adds no checks.

### Check committed settings

Check out the commit containing the proposed file. Choose one command for its location.

```sh
# Optional root .veerc.json
vee diff HEAD...HEAD --config

# Required file at a repository-relative path
vee diff HEAD...HEAD --config-path .config/vee/config.json
```

The commit is its own merge base. Both commands use text output so they also work with workflow and Dockerfile checks before the v6 cutover. Staged and unstaged edits have no effect. Use `--config-path .veerc.json` to catch a missing root file. Check the exit status and stderr, then run the usual PR comparison separately.

If invalid baseline settings block a repair, omit the settings option. Explicit flags alone can reproduce the intended scope, for example `vee diff --staged --mise-min-version --mise-lock-expanded`. Check the repair commit as above. The original range still uses the old settings until its merge base changes.

## Validation, resources and status

Reject invalid UTF-8 and unpaired UTF-16 surrogate escapes before decoding settings. Preserve valid surrogate pairs and literal replacement characters in directory names. Reject empty files, malformed or trailing JSON, nulls, duplicate decoded keys, case variants, unknown keys, wrong types and nonregular entries. Distinguish absence from a missing object or failed Git read. Reject files over 1 MiB while streaming, before buffering the full blob. Use the [staged budget](git-snapshot.md#staged-resource-limits) including the 8 MiB combined limit for settings and manifest blob reads. A valid file can push a staged comparison over that limit. Fail the comparison instead of dropping settings. For revisions give the settings lookup and read the same limits in a separate budget. Do not fetch missing objects or change the index or working tree.

| Status | Output |
| --- | --- |
| 0 | Complete comparison, including empty results |
| 1 | Settings or snapshot failure gives stderr and no report. An incomplete comparison preserves confirmed changes and diagnostics. |
| 2 | Invalid arguments give usage on stderr before Git access |

## Compatibility and acceptance

Preserve [existing pair rules](mise-lock.md), including lock-only updates. Select the report version by effective scope even for empty results. The input lock format, report schema, settings grammar and CLI release evolve independently. Settings do not support schema pins, workspace ownership, inheritance or policy rules. The [local validation command](#check-a-proposed-settings-file) checks file patterns only in custom manager configurations. These patterns do not select settings files.

| Compatibility | What to check before adding `--config` |
| --- | --- |
| Schema | Readers support the effective version, including empty v3 results. |
| Comparison | Minimum-only settings can add a `minimum:mise` row while keeping v1. Inspect the selected options as well as the version. |
| Consumer | Include [grouped updates](staged-diff.md#reading-a-report) when counting changes. |

### Acceptance checks

- Compare the Action and CLI on the same revisions with empty and incomplete results. Check the exit status, confirmed changes and diagnostics. Preserve Action outputs.
- Verify both Action execution paths pass a literal path and stop on unsupported options. Test explicit and default false inputs.

- With no opt-in, ignore invalid and oversized files. With opt-in, reject invalid settings even when explicit flags select the same checks. An invalid CLI invocation takes precedence over either case.
- Accept exactly 1 MiB of settings and 8 MiB of combined staged reads. Reject one extra byte at each boundary. Check the same revisions with a separate settings budget.
- Compare configured and explicit runs on identical snapshots. Require matching text, JSON, diagnostics, exit status, counts and completeness.
- Cover root, hidden and fixed pairs, two independent updates, request-only, lock-only, joint, missing, ambiguous, orphan and partial cases.
- Exercise every table row, conflicting flags, invalid inputs, symlinks, directories, missing objects and sizes at and above the limit.
- Vary the index, working tree, left tip and target independently. Repeat historical comparisons and verify the index and working tree stay unchanged.
- Replay all supported formats from files and stdin without Git or settings. Check older readers and a consumer that ignores the version.

## Migration examples

Existing scripts can keep their commands. To adopt settings, upgrade the writer and reader first. Compare the same staged snapshots before switching a CI check. Use the same flags for text and JSON.

```sh
vee diff --staged --json > previous.json &&
  vee diff --staged --config --json > configured.json &&
  vee show previous.json &&
  vee show configured.json
```

Check each exit status before consuming output. On exit 1, replay a nonempty report to see confirmed changes and diagnostics. Stop the check if there is no report. Do not treat an incomplete comparison as a successful count.

For a consumer that needs only declarations, keep `vee diff --staged --json`. To request the legacy lock scope regardless of project defaults, keep `vee diff --staged --mise-lock --json`. With only `minVersion` and `lockfile` settings, adding `--config` still selects v2 and can enable `min_version` checks.

## Reader experiment

Go 1.26.0 built three historical readers from local Git archives. Each synthetic repository staged a Node lock change from 22.1.0 to 22.2.0. The [Spike 1 writer](https://github.com/gkzz/vee/pull/184) produced v1 with declarations only, v2 with the fixed pair and legacy flag, and v3 with a configured root pair. File and stdin gave identical exit statuses.

| Reader commit | v1 | v2 | v3 |
| --- | --- | --- | --- |
| c98af05 | 0 | 1 | 1 |
| 45c3535 | 0 | 0 | 1 |
| 93fd8a8 | 0 | 0 | 0 |

Older readers rejected unknown versions. In contrast, `jq '.changes | length'` returned zero on all three reports. Only v1 had zero logical updates. For these complete fixtures, the following count gives 0, 1 and 1. This example assumes a trusted writer. Use show to check report structure and replay partial results.

```sh
jq -e '
  if .complete != true then error("incomplete report")
  elif .schemaVersion == 1 then (.changes | length)
  elif .schemaVersion == 2 then (.changes | length) + (.miseLock.updates | length)
  elif .schemaVersion == 3 then (.changes | length) + ([.misePairs[].updates[]] | length)
  else error("unknown schema") end
' configured.json
```
