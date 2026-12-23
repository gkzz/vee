# vee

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

vee also compares strings and [tool tables](docs/specs/mise.md#tool-tables) in `[tools]` in `mise.toml` and `.mise.toml` at any depth and in the root `.config/mise/config.toml`. For tool tables, vee compares the requested `version` and ignores changes to `minimum_release_age`. The `version` string is required. The optional `minimum_release_age` must also be a string. By default, vee ignores the top-level `min_version`.

To compare the [minimum required mise version](docs/specs/mise.md#minimum-required-mise-version), add `--mise-min-version` to either diff mode.

```sh
vee diff --staged --mise-min-version
vee diff origin/main...HEAD --mise-min-version --json
```

A change to `min_version` appears as `minimum:mise`. JSON stays at v1. Update older versions of `vee show` and any readers that check declaration types before enabling the option. They may reject the new `minimum` type.

For npm and mise, vee orders only exact numeric `x.y.z` versions. It shows both values for range or alias edits and marks their order as unknown. By default, vee ignores lockfiles. It does not resolve a build graph or assess upgrade safety.

Use [`--mise-lock`](docs/specs/mise-lock.md) to compare `.config/mise/config.toml` with its sibling `mise.lock`. When either file changes, vee checks each snapshot for lockfile format 1 or 4. Other formats make the comparison incomplete. In both formats, matching entries must omit `options` or use an empty table. Earlier builds ignored options in format 1.

This mode counts a tool once when its request, locked version or both change. It uses JSON v2 with `--json`. Read grouped updates from `miseLock.updates` and other changes from `changes`.

The expanded mise scope in [Discussion #176](https://github.com/gkzz/vee/discussions/176#discussioncomment-20647767) will use JSON v3 when explicitly selected with `--json`, including empty results. `vee diff` still writes JSON v1 or v2. The expanded-scope CLI option is not yet available.

```sh
vee diff --staged --mise-lock
vee diff origin/main...HEAD --mise-lock --json > report.json
vee show report.json
```

When `vee diff` or `vee show` prints `No dependency changes.`, the comparison found no changes to the declarations vee checks. Dependencies outside that scope may still have changed. By default, a lockfile update alone produces this message.

| Exit | Meaning |
| --- | --- |
| 0 | Complete comparison, including downgrades |
| 1 | Failed or incomplete comparison |
| 2 | Invalid arguments |

With [JSON version 1](docs/specs/staged-diff.md#json-output), check `complete` and `diagnostics` before using `changes`. An incomplete report keeps confirmed changes. A failure can leave stdout empty.

## Read a saved report

[`vee show`](docs/specs/show.md) displays a saved JSON v1, v2 or v3 report as text. You can read a CI artifact outside the repository without Git or network access.

```sh
vee show report.json
vee show - < report.json
```

Both inputs have a 32 MiB limit. Use `-` to read standard input. An incomplete report prints confirmed changes on stdout and diagnostics on stderr, then exits with 1. An invalid report exits with 1 and leaves stdout empty.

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
