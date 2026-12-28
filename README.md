# vee

[![Lint](https://github.com/gkzz/vee/actions/workflows/lint.yml/badge.svg)](https://github.com/gkzz/vee/actions/workflows/lint.yml)
[![Test](https://github.com/gkzz/vee/actions/workflows/test.yml/badge.svg)](https://github.com/gkzz/vee/actions/workflows/test.yml)

See what changed in your dependencies.

vee compares Go, npm and mise dependency declarations across local Git snapshots. Use it before committing changes or reviewing a pull request. Comparison requires no network access.

## Use

From this repository, run `go install ./cmd/vee` with Go 1.26 or later. Put your Go binary directory on `PATH`.

```sh
# Compare HEAD with the Git index
vee diff --staged

# Compare the merge base with the pull request head
vee diff origin/main...HEAD

# Read the same changes as JSON
vee diff origin/main...HEAD --json
# The option can also precede the range
vee diff --json origin/main...HEAD
```

The [staged comparison](docs/specs/staged-diff.md) ignores unstaged edits. In CI, check out the target commit and provide both refs and enough history to establish a unique merge base. The [revision comparison](docs/specs/revision-diff.md) never fetches missing objects.

vee compares direct and indirect requirements in `go.mod` and the `dependencies` and `devDependencies` sections of [`package.json`](docs/specs/package-json.md). For example, a staged textlint upgrade looks like this.

```text
package.json
  ↑ devDependencies:textlint  15.8.0 → 16.1.4

1 changed requirement
```

vee also compares strings and [tool tables](docs/specs/mise.md#tool-tables) in `[tools]` in `mise.toml` and `.mise.toml` at any depth and in the root `.config/mise/config.toml`. For tool tables, vee compares the requested `version` and ignores changes to `minimum_release_age`. The `version` string is required. The optional `minimum_release_age` must also be a string. Without settings or flags, vee ignores the top-level `min_version`.

Run `vee diff --staged --mise-task-tools` or `vee diff origin/main...HEAD --mise-task-tools` to compare [tools declared in mise tasks](docs/specs/mise-task-tools.md). Each task has its own tool versions. vee never runs the tasks. With this flag, JSON v5 records the enabled checks even when nothing changes.

To compare the [minimum required mise version](docs/specs/mise.md#minimum-required-mise-version), add `--mise-min-version` to either diff mode.

```sh
vee diff --staged --mise-min-version
vee diff origin/main...HEAD --mise-min-version --json
```

A change to `min_version` appears as `minimum:mise`. Without lock comparison, JSON stays at v1. Update older versions of `vee show` and any readers that check declaration types before enabling the option. They may reject the new `minimum` type.

For npm and mise, vee orders only exact numeric `x.y.z` versions. It shows both values for range or alias edits and marks their order as unknown. Without settings or flags, vee ignores lockfiles. It does not resolve a build graph or assess upgrade safety.

Use `--mise-lock` for `.config/mise/` or [`--mise-lock-expanded`](docs/specs/mise-lock.md#root-level-grouping) to include the root pair. Add `--mise-lock-dir .config/flutter` to expanded scope to compare an adjacent mise configuration and lockfile there. Repeat the option for other directories. [Explicit selection](docs/specs/mise-lock.md#explicit-directories) records the scope in JSON v4 (v5 with task checks) even when nothing changes. Add `--json` to change only the output format.

```sh
vee diff --staged --mise-lock
vee diff origin/main...HEAD --mise-lock --json > report.json
vee show report.json
```

When `vee diff` or `vee show` prints `No dependency changes.`, the comparison found no changes to the declarations vee checks. Dependencies outside that scope may still have changed. With declaration-only scope, a lockfile update alone produces this message.

| Exit | Meaning |
| --- | --- |
| 0 | Complete comparison, including downgrades |
| 1 | Failed or incomplete comparison |
| 2 | Invalid arguments |

With [JSON version 1](docs/specs/staged-diff.md#json-output), check `complete` and `diagnostics` before using `changes`. An incomplete report keeps confirmed changes. A failure can leave stdout empty.

## Use project settings

Only `vee diff --config` reads [project settings](docs/specs/project-settings.md). Without the flag, vee skips lookup and validation. With it, this root `.veerc.json` selects the same scope as `--mise-min-version --mise-lock-expanded`.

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

Staged comparisons read HEAD. Revision comparisons read the merge base. Both sides use that one file. Adding the file in a PR has no effect until it reaches the baseline. Preview the scope with explicit flags. Removing it or turning off a feature in the target leaves the current review unchanged.

Omit either feature or use false to leave it off. Flags override defaults per feature. For example, `--mise-lock` keeps the configured `min_version` check and selects only the fixed pair.

```sh
# Existing declaration-only comparison (v1)
vee diff --staged --json

# With the example above, include minimum and expanded locks (v3)
vee diff --staged --config --json
vee diff --config origin/main...HEAD --json

# Keep the configured minimum and choose only the fixed pair (v2)
vee diff --staged --config --mise-lock --json
```

**Before adding `--config` to scripts**, check the reader and the comparison scope. Enabling only `minVersion` can add rows even in v1. Counting only `changes` misses grouped updates in `miseLock.updates` or `misePairs[].updates`. Check the exit status, `schemaVersion` and `complete` before counting. For display, use `vee show` with a reader that supports the selected report version.

A missing file or `{}` uses the defaults. With `--config`, an empty file, malformed JSON, unknown or duplicate keys, nulls, incorrect types or read failures stop comparison with exit 1 and no report. Explicit feature flags still require valid settings. Only regular Git blobs up to 1 MiB qualify. The staged 8 MiB combined limit includes the settings blob. Revision settings use a separate budget.

### Check a proposed settings file

A comparison uses the baseline settings, so it can succeed even if the target introduces an invalid file. To check a committed candidate before merging, check it out and run the following command.

```sh
vee diff HEAD...HEAD --config --json
```

The commit is its own merge base. This checks the committed settings and normally reports zero changes. It ignores staged and unstaged edits. A missing file also passes. Check the exit status and stderr for settings or Git errors. Run the usual PR comparison separately to review dependency changes.

On pull requests, this repository’s [Test workflow](.github/workflows/test.yml) runs the command above with vee built from the proposed merge commit. The [`.veerc.json`](.veerc.json) file enables `min_version` checks and expanded lockfile comparisons. The separate Renovate job uses `--mise-min-version --mise-lock`, so it checks only the lockfile under `.config/mise/`.

If invalid baseline settings block a repair, omit `--config` and select the intended scope explicitly. For example, use `vee diff --staged --mise-min-version --mise-lock-expanded` for both features. Check the repair commit as above. The original range still uses the old baseline until its merge base changes.

## Read a saved report

Use [`vee show`](docs/specs/show.md) to read a saved JSON report offline from a file or standard input.

```sh
vee show report.json
vee show - < report.json
```

In CI, save the original exit status from `vee diff`. Displaying a report cannot recover that status.

## Migration

Text remains the default, even in a pipe. Replace `--format json` with `--json` and remove `--format text`.

[Discussion #120](https://github.com/gkzz/vee/discussions/120) resets the pre-release JSON v1 contract. Check for `schemaVersion` instead of `schema_version`. Both pre-release formats used the number 1. Update scripts to read `manager` (`gomod` or `npm`), `packageFile` and `depName`. Each present side has a `depType` and a `value`. A missing side is null.

Use `changeType` for additions, removals and modifications. Filter on `versionChange` for direction. This example runs `jq` only if vee completes the comparison. It finds downgrades even when the dependency type changes.

```sh
report=$(vee diff --staged --json) &&
  printf '%s\n' "$report" | jq '.changes[] | select(.versionChange == "downgrade")'
```

A unique npm section move within one file now counts once. Changes to the Go `// indirect` marker also count. Diagnostic paths use `packageFile` and codes use lowerCamelCase.

**Breaking change.** Both diff modes now include mise by default. JSON v1 adds the `mise` manager and `unsupportedMiseDeclaration` diagnostic. Counts and exit statuses can change. An array or unsupported table under `[tools]` in a changed file makes the report incomplete and suppresses that file’s rows.

The switch to local comparison removed `review`, `sync` and `evidence`. Use `vee diff --staged` for local inspection. Replace any security gate with a separate scanner and policy check. The [previous implementation](https://github.com/gkzz/vee/tree/archive/review-engine-v1) remains available for reference.

See the [documentation](docs/README.md) and [contributing guide](CONTRIBUTING.md).

## License

[MIT](LICENSE)
