# mise tool declarations

**Approved** in [Discussion #119](https://github.com/gkzz/vee/discussions/119).

Both diff modes compare requested versions in the top-level `[tools]` table. By default, exclude the top-level `min_version`, which specifies the oldest supported version of mise itself.

Use `--mise-min-version` to include `min_version`. Use `--mise-lock` or `--mise-lock-expanded` to compare [locked versions](mise-lock.md).

Under the approved [project settings contract](project-settings.md), `--config` requests settings from the baseline. A missing file or an empty object enables neither feature. Set `minVersion.enabled` or `lockfile.enabled` to true under `managers.mise` to enable the corresponding comparison. Explicit CLI flags take precedence.

## Tool tables

**Approved** in [Discussion #158](https://github.com/gkzz/vee/discussions/158#discussioncomment-20568127).

Compare a string declaration and a table with the same string `version` as equal. Accept an optional string `minimum_release_age`. Apply the same rules to inline tables, nested tables and dotted keys.

```toml
[tools]
maestro = { version = "cli-2.11.0", minimum_release_age = "14d" }
```

For tools, `complete: true` covers requested versions only. Ignore additions, changes and removals of the release policy. When both fields change, report the version change once using the existing `mise` manager and `tools` type. Never substitute a resolved version.

A missing or non-string `version`, a non-string `minimum_release_age` or any other field makes the table [unsupported](#unsupported-declarations).

## Minimum required mise version

**Approved** in [Discussion #146](https://github.com/gkzz/vee/discussions/146#discussioncomment-20566275).

Use `vee diff --staged --mise-min-version` or `vee diff A...B --mise-min-version` to include the top-level `min_version` in the same files. The option applies only to `diff`. Place it before or after the target and in either order with `--json`. Follow the [CLI conventions](cli.md) for duplicates, explicit values, help and usage errors.

Compare decoded strings by path using the tool version ordering below. Preserve empty strings and skip equal strings. Count each addition, modification or removal once. Never consult installed versions or lockfiles.

Use `minimum:mise` in text. Keep JSON v1 with manager `mise`, name `mise` and type `minimum` on each present side. Match by path, type and name. A change from `min_version` to a tool named `mise` produces a removal and an addition. For the same path and name, sort `minimum` before `tools`.

If either side has a non-string `min_version`, omit that entry on both sides. Report `unsupportedMiseMinVersion` once per path without echoing the value. Keep comparable tool changes, mark the report incomplete and exit 1. Existing file-level errors still apply.

Check additions, increases, decreases and removals in both modes with and without each CLI option and with `--config`. Verify the default exclusions, text escaping, JSON nulls and [saved report playback](show.md) from files and stdin. Update strict readers before opting in. Older readers may reject `minimum` even though the schema version stays at 1.

## How vee compares entries

Match repository-relative Git paths case-sensitively. Treat each file independently. Do not apply mise discovery, precedence, inheritance or environment selection rules.

| Include | Exclude |
| --- | --- |
| Any file named `mise.toml` or `.mise.toml`, including `apps/api/.mise.toml` | `mise.local.toml`, `mise.production.toml`, `.tool-versions` and `mise.lock` |
| The exact path `.config/mise/config.toml` at the repository root | `apps/api/.config/mise/config.toml`, `mise/config.toml` and `.mise/config.toml` |

Reject a table header that redefines a table created by a dotted key. For syntax errors, report the location without echoing input values.

Parse both available sides of each changed regular file as UTF-8 TOML. A missing `[tools]` table contributes no tool entries. Ignore task tools unless the [planned task comparison](mise-task-tools.md) flag is enabled. Ignore settings, alias definitions and environment variables. A tool named `min_version` under `[tools]` remains a tool.

Match by file path and decoded tool key. Keep quoted names such as `"go:example.org/tool"` intact without the delimiters. Ignore syntax changes when dotted keys or different quotes decode to the same entry. Never render templates or resolve aliases.

Compare decoded strings without trimming. Skip equal values. Count a key rename or a move between files as a removal and an addition. Never pair a mise tool with a Go module or npm package.

| Before | After | `changeType` | `versionChange` |
| --- | --- | --- | --- |
| Missing | `""` | `added` | `null` |
| `latest` | Missing | `removed` | `null` |
| `1.27.3` | `1.27.4` | `modified` | `upgrade` |
| `2.10.0` | `2.9.0` | `modified` | `downgrade` |
| `temurin-21` | `temurin-25` | `modified` | `unknown` |
| `lts` | `22.0.0` | `modified` | `unknown` |

Reuse npm’s exact `x.y.z` ordering. Compare three ASCII digit sequences numerically. Each part can be zero but cannot have leading zeros. For other distinct strings, keep both values and report `unknown`. This alone leaves the comparison complete.

## Output and errors

Both `vee diff --staged` and `vee diff A...B` use the [shared report contract](staged-diff.md). Sort by package file, then by tool name within each mise file. Preserve Go and npm ordering and fields.

The text for [dotfiles #90](https://github.com/gkzz/dotfiles/pull/90/files) looks like this.

```text
mise.toml
  ↑ tools:go  1.27.3 → 1.27.4

1 changed requirement
```

The same comparison with `--json` produces this report.

```json
{
  "schemaVersion": 1,
  "complete": true,
  "changes": [
    {
      "manager": "mise",
      "packageFile": "mise.toml",
      "depName": "go",
      "before": { "depType": "tools", "value": "1.27.3" },
      "after": { "depType": "tools", "value": "1.27.4" },
      "changeType": "modified",
      "versionChange": "upgrade"
    }
  ],
  "diagnostics": []
}
```

### Unsupported declarations

Consider a changed file with an unchanged array.

```diff
 [tools]
 go = ["1.26.0", "1.27.0"]
-pnpm = "12.23.0"
+pnpm = "12.24.0"
```

Omit all rows for this file, including pnpm. For JSON v5, apply this restriction to top-level rows and follow the [partial comparison rules](mise-task-tools.md#partial-comparisons) for tasks. Preserve confirmed rows from other files. Apply this rule if either side contains a tool array or an unsupported tool table. A transition between supported and unsupported declarations must never appear as an addition or removal.

Return 1. In text, print `Comparison incomplete` and confirmed rows without a total. Explain the limitation on stderr. In JSON, set `complete` to false and include a diagnostic like this one.

```json
{
  "packageFile": "mise.toml",
  "code": "unsupportedMiseDeclaration",
  "message": "Cannot compare tools.go because its value is an array or an unsupported table."
}
```

Identify affected keys in deterministic order. Never echo unsupported field values or select a version from an array.

| Other cases | Expected behavior |
| --- | --- |
| Complete comparison | Exit 0. Keep the existing empty report when nothing changed. |
| Nonregular file or blocked ancestor | Exit 1 with an incomplete report. Use `nonRegularManifest` or `manifestAbsenceUnverified`. |
| Malformed TOML, duplicate keys, invalid UTF-8, non-table `tools` or a non-string scalar tool value | Exit 1 with empty stdout. Identify the file, side and cause on stderr. |
| Git, limit, encoding or snapshot failure | Exit 1 with empty stdout and an explanation on stderr. |
| Invalid arguments | Exit 2 with usage on stderr. |

Fatal errors take precedence over incomplete results. Keep existing snapshot protections and shared staged resource limits. Never write to the repository, execute mise or tasks, fetch objects or contact the network.

### Compatibility

Keep JSON v1. Adding a manager by default changes counts and can change exit statuses. Document this breaking change in the implementation PR and release notes. Consumers should handle unfamiliar manager values and diagnostic codes explicitly.

## Checks on real PRs

We exported each file from the listed commits. The standalone Go trial used BurntSushi/toml v1.6.0. It compared both tool strings and the top-level `min_version`. The default comparison excludes that top-level key.

| PR and snapshots | Observed in the trial | Expected mise rows by default |
| --- | --- | --- |
| [dotfiles #90](https://github.com/gkzz/dotfiles/pull/90/files) · `295afb8` → `6066f81` | `tools.go` changed from 1.27.3 to 1.27.4 | One upgrade |
| [dotfiles #116](https://github.com/gkzz/dotfiles/pull/116/files) · `d8504a4` → `0e6c675` | `tools.pnpm` changed from 12.23.0 to 12.24.0 | One upgrade |
| [vee #9](https://github.com/gkzz/vee/pull/9/files) · `4e1e232` → `29ade84` | `.config/mise/config.toml` added `tools.go` at 1.26.0 | One addition |
| [vee #25](https://github.com/gkzz/vee/pull/25/files) · `0017da6` → `e2d35d4` | `min_version` changed from 2026.11.12 to 2026.11.14 | None |
| [dotfiles #104](https://github.com/gkzz/dotfiles/pull/104/files) · `79466bb` → `dcdbff6` | Identical `mise.toml` files | None |

The trial did not test file discovery, Git snapshot selection, ordering, incomplete reports or CLI output. These examples do not cover `.mise.toml`.

## Acceptance criteria

- Replay the five cases with local fixtures in both modes and formats. Check the expected rows, diagnostics, exit status and both output streams.
- Test nested and hidden filenames, case sensitivity, the root-only exception, renames, file moves and excluded paths. Ignore malformed files outside the changed inputs.
- Cover missing and empty strings, quoted keys, escapes that decode to the same string, very long numeric components, leading zeros, aliases, vendor strings and surrounding whitespace.
- By default, check that edits to alias definitions, tasks, settings or top-level `min_version` alone produce a complete empty report for supported files.
- Check tool table additions, removals, simultaneous policy and version changes, policy-only edits and conversions between supported forms in both directions. Replay saved JSON with `vee show`.
- Test arrays and unsupported tables on either side, including unchanged unsupported entries. Preserve unaffected Go, npm and mise rows. Test fatal input alongside unsupported declarations.
- Compare identical snapshots through both modes. Verify staged isolation, shared limits, revalidation, merge-base selection and offline operation.
