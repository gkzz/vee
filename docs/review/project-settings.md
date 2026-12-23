# Draft specification for project comparison settings

**Proposed** in [Discussion #185](https://github.com/gkzz/vee/discussions/185). This branch shows the candidate contract for review. [The approved CLI](../specs/cli.md) still requires explicit lock selection. See the [draft ADR](project-settings-decision.md) for alternatives.

## Input and selection

For a valid diff invocation, read at most one regular Git blob at the exact root path `.veerc.json`. Do not follow links or load global or nested settings. Use HEAD for `--staged` and the unique merge base for `A...B`. No HEAD in an unborn repository means no settings. Use the same options for both snapshots. Help, argument errors and [show](../specs/show.md) never consult settings.

```json
{
  "managers": {
    "mise": {
      "minVersion": { "enabled": true },
      "lockfile": { "enabled": true }
    }
  }
}
```

Every key is optional. The example lists all allowed keys and nesting levels. Each object can be empty. Omission inherits the built-in default, currently off. False leaves a feature off unless a flag enables it. True enables it. Only booleans are valid for enabled.

## Precedence and examples

Explicit CLI options override project settings per feature. Built-in defaults apply last. Accept one `--no-config` before or after the target to skip settings entirely. Other explicit flags still apply. Reject duplicates, assigned flag values and both lock flags with the existing usage error before Git access.

| Baseline | Command | Effective comparison | JSON |
| --- | --- | --- | --- |
| Missing or empty object | `vee diff --staged --json` | Declarations | v1 |
| Minimum only | `vee diff --staged --json` | Include minimum | v1 |
| Example | `vee diff origin/main...HEAD --json` | Minimum and expanded locks | v3 |
| Example | `vee diff --staged --mise-lock --json` | Minimum and fixed pair | v2 |
| Example | `vee diff --no-config --staged --json` | Declarations | v1 |
| Both false | `vee diff --staged --mise-min-version --mise-lock-expanded --json` | Minimum and expanded locks | v3 |

A PR adding settings for the first time does not apply or check them until they reach the baseline. Preview comparison scope with the matching flags. Test file parsing against a disposable baseline containing the file. Disabling or deleting settings in a target cannot suppress a lock update in that comparison.

## Validation, resources and status

Reject empty files, malformed or trailing JSON, nulls, duplicate decoded keys, case variants, unknown keys, wrong types and nonregular entries. Distinguish absence from a missing object or failed Git read. Reject files over 1 MiB while streaming, before buffering the full blob. Use the [staged budget](../specs/git-snapshot.md#staged-resource-limits) including the combined manifest limit. For revisions give the settings lookup and read the same limits in a separate budget. Do not fetch missing objects or change the index or working tree.

| Status | Output |
| --- | --- |
| 0 | Complete comparison, including empty results |
| 1 | Settings or snapshot failure gives stderr and no report. An incomplete comparison preserves confirmed changes and diagnostics. |
| 2 | Invalid arguments give usage on stderr before Git access |

## Compatibility and acceptance

Preserve [existing pair rules](../specs/mise-lock.md), including lock-only updates. Select the report version by effective scope even for empty results. The input lock format, report schema, settings grammar and CLI release evolve independently. No schema pin, file patterns, workspace ownership, inheritance, policy or validation command.

Before enabling defaults, audit consumers. A bare command can switch from v1 to v3. A script counting only changes misses grouped updates. Check schemaVersion and complete, handle diagnostics and count each pair update once. Prefer offline show for display. To keep caller control, upgrade the binary before adding the bypass flag.

- Compare configured and explicit runs on identical snapshots. Require matching text, JSON, diagnostics, exit status, counts and completeness.
- Cover root, hidden and fixed pairs, two independent updates, request-only, lock-only, joint, missing, ambiguous, orphan and partial cases.
- Exercise every table row, conflicting flags, invalid inputs, symlinks, directories, missing objects and sizes at and above the limit.
- Vary the index, working tree, left tip and target independently. Repeat historical comparisons and verify the index and working tree stay unchanged.
- Replay all three formats from files and stdin without Git or settings. Check older readers and a consumer that ignores the version.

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
' report.json
```
