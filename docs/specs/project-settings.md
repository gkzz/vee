# Project comparison settings

Status — **Approved** for explicit opt-in in [Discussion #185](https://github.com/gkzz/vee/discussions/185#discussioncomment-20654034) and for configuration responsibilities in [Discussion #339](https://github.com/gkzz/vee/discussions/339#discussioncomment-20877191). See [ADR 0017](../development/adr/0017-project-settings.md) for the opt-in decision.

## Configuration responsibilities

Use `.veerc.json` as the primary place to select recurring dependency checks. The CLI selects which snapshots to compare and how to display results. The CI workflow decides when to run a review.

Keep vee usable without a settings file and preserve explicit overrides for one-off reviews. Local and CI reviews should be able to share the same settings. When project settings can express a check, avoid adding a manager-specific CLI flag or Action input. Version the JSON report independently of the settings schema. A proposed settings change must never weaken its own review.

### Rollout

The current [input and selection rules](#input-and-selection) remain in effect until each migration is approved. The GitHub Action still uses explicit inputs. CI integration and schema changes require separate decisions.

1. Extend the opt-in settings to cover the remaining checks, including mise task tools and extra lockfile directories.
2. Preview proposed settings against the baseline so reviewers can see which checks and dependency updates would disappear.
3. Establish compatibility, an opt-out and a migration path before enabling automatic discovery.
4. Review redundant CLI flags and Action inputs once their users can run the same checks through project settings.

## Input and selection

Only `vee diff --config` requests project settings. Without the flag, skip both lookup and validation, even if the repository contains an invalid file. Existing Action inputs do not opt in.

With the flag, read at most one regular Git blob at the exact root path `.veerc.json`. Do not follow links or load global or nested settings. Use HEAD for `--staged` and the unique merge base for `A...B`. No HEAD in an unborn repository means no settings. Use the same options for both snapshots. Help, argument errors and [show](show.md) never consult settings.

The [combined example](../usage/examples/project-settings/minimum-version-and-lockfiles/.veerc.json) lists all allowed keys and nesting levels. Every key is optional. Each object can be empty. Omission inherits the built-in default, currently off. False leaves a feature off unless a flag enables it. True enables it. Only booleans are valid for `enabled`. The `minVersion` feature selects `--mise-min-version` behavior. The `lockfile` feature selects `--mise-lock-expanded` behavior unless the caller specifies `--mise-lock`.

## Precedence and examples

Explicit CLI options override project settings per feature. Use the built-in default for a feature only when neither the CLI nor the project settings specify a value for it. Accept `--config` once before or after the target. It takes no path or value. Other explicit flags still apply. Reject duplicates, assigned flag values and both lock flags with the existing usage error before Git access.

See the [project settings examples](../usage/dependency-coverage.md#project-settings-examples) for commands and report versions. With both features set to false, `--config --mise-min-version --mise-lock-expanded` still enables both. A missing file or `{}` leaves the built-in defaults in effect unless flags override them.

A PR adding settings for the first time does not apply or check them until they reach the baseline. Preview comparison scope with the matching flags. Disabling or deleting settings in a target cannot suppress a lock update in that comparison.

## Check a proposed settings file

Check out the commit containing the proposed file and run:

```sh
vee diff HEAD...HEAD --config --json
```

The commit is its own merge base. This checks the committed settings and normally reports zero changes. Staged and unstaged edits have no effect. A missing file also passes. Check the exit status and stderr, then run the usual PR comparison separately.

If invalid baseline settings block a repair, omit `--config`. Explicit flags alone can reproduce the intended scope, for example `vee diff --staged --mise-min-version --mise-lock-expanded`. Check the repair commit as above. The original range still uses the old settings until its merge base changes.

## Validation, resources and status

Reject empty files, malformed or trailing JSON, nulls, duplicate decoded keys, case variants, unknown keys, wrong types and nonregular entries. Distinguish absence from a missing object or failed Git read. Reject files over 1 MiB while streaming, before buffering the full blob. Use the [staged budget](git-snapshot.md#staged-resource-limits) including the 8 MiB combined limit for settings and manifest blob reads. A valid file can push a staged comparison over that limit. Fail the comparison instead of dropping settings. For revisions give the settings lookup and read the same limits in a separate budget. Do not fetch missing objects or change the index or working tree.

| Status | Output |
| --- | --- |
| 0 | Complete comparison, including empty results |
| 1 | Settings or snapshot failure gives stderr and no report. An incomplete comparison preserves confirmed changes and diagnostics. |
| 2 | Invalid arguments give usage on stderr before Git access |

## Compatibility and acceptance

Preserve [existing pair rules](mise-lock.md), including lock-only updates. Select the report version by effective scope even for empty results. The input lock format, report schema, settings grammar and CLI release evolve independently. No schema pin, file patterns, workspace ownership, inheritance, policy or validation command.

| Compatibility | What to check before adding `--config` |
| --- | --- |
| Schema | Readers support the effective version, including empty v3 results. |
| Comparison | Minimum-only settings can add a `minimum:mise` row while keeping v1. Inspect the selected options as well as the version. |
| Consumer | Include [grouped updates](staged-diff.md#reading-a-report) when counting changes. |

### Acceptance checks

- With no opt-in, ignore invalid and oversized files. With opt-in, reject invalid settings even when explicit flags set both features. An invalid CLI invocation takes precedence over either case.
- Accept exactly 1 MiB of settings and 8 MiB of combined staged reads. Reject one extra byte at each boundary. Check the same revisions with a separate settings budget.
- Compare configured and explicit runs on identical snapshots. Require matching text, JSON, diagnostics, exit status, counts and completeness.
- Cover root, hidden and fixed pairs, two independent updates, request-only, lock-only, joint, missing, ambiguous, orphan and partial cases.
- Exercise every table row, conflicting flags, invalid inputs, symlinks, directories, missing objects and sizes at and above the limit.
- Vary the index, working tree, left tip and target independently. Repeat historical comparisons and verify the index and working tree stay unchanged.
- Replay all three formats from files and stdin without Git or settings. Check older readers and a consumer that ignores the version.

## Migration examples

Existing scripts can keep their commands. To adopt settings, upgrade the writer and reader first. Compare the same staged snapshots before switching a CI check. Use the same flags for text and JSON.

```sh
vee diff --staged --json > previous.json &&
  vee diff --staged --config --json > configured.json &&
  vee show previous.json &&
  vee show configured.json
```

Check each exit status before consuming output. On exit 1, replay a nonempty report to see confirmed changes and diagnostics. Stop the check if there is no report. Do not treat an incomplete comparison as a successful count.

For a consumer that needs only declarations, keep `vee diff --staged --json`. To request the legacy lock scope regardless of project defaults, keep `vee diff --staged --mise-lock --json`. Adding `--config` to that command still selects v2 but can enable `min_version` checks.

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
