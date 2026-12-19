# vee

See what changed in your dependencies.

vee compares Go and npm dependency declarations across local Git snapshots. Use it before committing changes or reviewing a pull request. Comparison requires no network access.

## Use

From this repository, run `go install ./cmd/vee` with Go 1.26 or later. Put your Go binary directory on `PATH`.

```sh
# Compare HEAD with the Git index
vee diff --staged

# Compare the merge base with the pull request head
vee diff origin/main...HEAD

# Read the same changes as JSON
vee diff origin/main...HEAD --json
```

The [staged comparison](docs/specs/staged-diff.md) ignores unstaged edits. In CI, check out the target commit and provide both refs and enough history to establish a unique merge base. The [revision comparison](docs/specs/revision-diff.md) never fetches missing objects.

vee compares direct and indirect requirements in `go.mod` and the `dependencies` and `devDependencies` sections of [`package.json`](docs/specs/package-json.md). For example, a staged textlint upgrade looks like this.

```text
package.json
  ↑ devDependencies:textlint  15.8.0 → 16.1.4

1 changed requirement
```

For npm, vee orders only exact numeric `x.y.z` versions. It shows both values for range or alias edits and marks their order as unknown. vee ignores lockfiles. It does not resolve a build graph or assess upgrade safety.

| Exit | Meaning |
| --- | --- |
| 0 | Complete comparison, including downgrades |
| 1 | Failed or incomplete comparison |
| 2 | Invalid arguments |

With [JSON version 1](docs/specs/staged-diff.md#json-output), check `complete` and `diagnostics` before using `changes`. An incomplete report keeps confirmed changes. A failure can leave stdout empty.

## Migration

Text remains the default, even in a pipe. Replace `--format json` with `--json` and remove `--format text`.

[Discussion #120](https://github.com/gkzz/vee/discussions/120) resets the pre-release JSON v1 contract. Check for `schemaVersion` instead of `schema_version`. Both versions use the number 1. Update scripts to read `manager` (`gomod` or `npm`), `packageFile` and `depName`. Each present side has a `depType` and a `value`. A missing side is null.

Use `changeType` for additions, removals and modifications. Filter on `versionChange` for direction. This example runs `jq` only if vee completes the comparison. It finds downgrades even when the dependency type changes.

```sh
report=$(vee diff --staged --json) &&
  printf '%s\n' "$report" | jq '.changes[] | select(.versionChange == "downgrade")'
```

A unique npm section move within one file now counts once. Changes to the Go `// indirect` marker also count. Diagnostic paths use `packageFile` and codes use lowerCamelCase.

The switch to local comparison removed `review`, `sync` and `evidence`. Use `vee diff --staged` for local inspection. Replace any security gate with a separate scanner and policy check. The [previous implementation](https://github.com/gkzz/vee/tree/archive/review-engine-v1) remains available for reference.

See the [documentation](docs/README.md) and [contributing guide](CONTRIBUTING.md).
