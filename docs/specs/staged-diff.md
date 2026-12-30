# Compare staged dependency declarations

**Approved** · [Discussion #120](https://github.com/gkzz/vee/discussions/120). This revises the output contracts in [#89](https://github.com/gkzz/vee/discussions/89), [#93](https://github.com/gkzz/vee/discussions/93) and [#95](https://github.com/gkzz/vee/discussions/95), and the npm matching rule in [#117](https://github.com/gkzz/vee/discussions/117). The [staged limits in #112](https://github.com/gkzz/vee/discussions/112) stay in force. Approval covers the behavior below. Implementation and verification follow separately.

Run `vee diff --staged` to compare dependency declarations in HEAD and the selected Git index. Add `--config` to apply the optional settings selected from HEAD. Without it, comparison behavior stays unchanged. Text is the default. For JSON v1, place `--json` before or after `--staged`. The help and usage text show both forms. The same format defaults apply to terminals, pipes and files. The former `--format` option is invalid.

The report covers Go `require` entries in `go.mod`, [npm declarations in package.json](package-json.md), and the approved [mise declarations](mise.md).

Follow the [Git snapshot rules](git-snapshot.md), including alternate indexes, intent-to-add entries and staged resource limits. Ignore unstaged edits. The command makes no network requests, installs no packages, resolves no dependencies and writes nothing to the repository. It does not infer imports from source code.

## Acceptance criteria

- Group text output by manifest path. Sort paths and declarations deterministically. Count each changed declaration once. A complete empty comparison prints `No dependency changes.`
- For additions and removals, show the available value. For edits to a value, show both values. Show both types for a type transition and label an unchanged version. Quote empty values, surrounding whitespace, quotes and the arrow separator as needed to distinguish the original values.
- For Go, use Go semantic version ordering. For npm and mise, compare exact numeric `x.y.z` values component by component, allowing zero but no leading zeros. Other distinct npm and mise values have unknown ordering. Unknown ordering alone leaves the comparison complete.
- Apply the [manifest correspondence rules](git-snapshot.md#manifest-correspondence). A unique Go file move alone produces no changes. Preserve module identity checks. Skip rows for ambiguous moves, changed module identities, nonregular manifests and paths whose absence cannot be verified. Keep confirmed rows from unaffected paths.
- A workspace, replacement or exclusion alone does not prevent Go declaration comparison. The result says nothing about build selection or upgrade safety.
- Compare HEAD with the selected index and ignore worktree edits. Revalidate HEAD and relevant index entries before output. Discard stale results and return an error if the snapshot changes or the second read fails.

## JSON output

These rules describe current output. After the [v6 migration](report-scope-v6.md#migration-checks), both comparison modes will use JSON v6 for every selection of checks.

With `--mise-task-tools`, use [JSON v5](mise-task-tools.md#json-v5) in every lock mode. Otherwise, the [mise lock comparison](mise-lock.md) uses JSON v2 with `--mise-lock` and JSON v3 with `--mise-lock-expanded` in both diff modes. Adding [explicit directories](mise-lock.md#explicit-directories) selects JSON v4. With `--config`, project settings can select expanded scope unless `--mise-lock` selects the fixed pair. The settings opt-in and report selection are specified in [project settings](project-settings.md).

### Reading a report

Check the [exit status](#output-and-exit-status), `schemaVersion` and `complete` before counting. An incomplete report retains confirmed changes. Read `diagnostics` and avoid reporting a total.

Count ungrouped rows in `changes` and include grouped updates when present. The fixed pair uses [`miseLock.updates`](mise-lock.md#saved-reports-and-acceptance-checks). Expanded scope uses [`misePairs[].updates`](mise-lock.md#json-v3). In [v5](mise-task-tools.md#json-v5), check `scope.miseLock` to identify the mode. Use a compatible [replay reader](show.md) for display.

### JSON v1

With `--json`, write one JSON object followed by a newline for complete and incomplete comparisons. Both output formats read the same comparison report. Text rendering does not encode or decode JSON.

The report contains `schemaVersion: 1`, `complete`, `changes` and `diagnostics`. Use lowerCamelCase and always include all fields, empty arrays and explicit nulls. Omit totals and commit metadata. A complete empty report is `{"schemaVersion":1,"complete":true,"changes":[],"diagnostics":[]}`.

Each change has `manager`, `packageFile`, `depName`, `before`, `after`, `changeType` and `versionChange`. `manager` is `gomod`, `npm` or `mise`. Each present side contains `depType` and its string `value`. A missing side is null. An empty string is present.

| Situation | `changeType` | `versionChange` |
| --- | --- | --- |
| Only after exists | `added` | `null` |
| Only before exists | `removed` | `null` |
| Only the type changed | `modified` | `unchanged` |
| The value increased or decreased | `modified` | `upgrade` or `downgrade` |
| Distinct values have equal version precedence | `modified` | `equalPrecedence` |
| Distinct values cannot be ordered | `modified` | `unknown` |

For Go, `depType` is `require` or `indirect`, based on the `// indirect` marker. For mise, use `tools` or the [opt-in `minimum` type](mise.md#minimum-required-mise-version). For npm, the types are `dependencies` or `devDependencies`.

### How vee matches declarations

First apply file correspondence. Within a matched file pair, match declarations by manager and name.

- Match identical types first, including unchanged declarations, then remove those pairs from further matching.
- Pair remaining declarations only when exactly one remains on each side for that name and the type transition is allowed. Go allows `require` ↔ `indirect`. npm allows `dependencies` ↔ `devDependencies`.
- Report unmatched old declarations as removals and unmatched new declarations as additions. Never guess from version similarity.
- Skip a matched pair only when both type and value are identical. Count each other pair once.

For example, if `foo` appears in both npm sections at versions 1.0.0 (production) and 2.0.0 (development), and only production 3.0.0 remains, report an upgrade from 1.0.0 and removal of the development entry. An npm move across files remains a removal and an addition. Use the destination path for a unique Go file move. Sort Go and mise rows by path and name. Break mise ties by type, with `minimum` first. Sort npm rows by path, section and name. Use the destination section for a matched move and the source section for a removal.

## Diagnostics

Set `complete` to true exactly when `diagnostics` is empty. Each diagnostic contains `packageFile`, a stable `code` and a human-readable `message`. Sort diagnostics by path and include several problems at one path. Consumers must handle new codes and must not parse message text.

| Stable `code` | Meaning |
| --- | --- |
| `ambiguousManifestMove` | vee cannot match a source and destination manifest. |
| `nonRegularManifest` | A manifest is not a regular file. |
| `manifestAbsenceUnverified` | An ancestor prevents confirmation that a manifest is absent. |
| `moduleIdentityChanged` | The Go module identity changed at the same path. |
| `unsupportedMiseMinVersion` | With `--mise-min-version`, a non-string minimum on either side suppresses only the minimum row. |
| `unsupportedMiseDeclaration` | A top-level tool uses an array or [unsupported tool table](mise.md#tool-tables) on either side. Omit all top-level rows for that file, including `min_version`. With `--mise-task-tools`, keep [independently comparable task changes](mise-task-tools.md#partial-comparisons). |

Keep confirmed changes from unaffected paths. Omit rows for paths whose correspondence or absence cannot be established. Removing a code, renaming it or changing its meaning breaks compatibility. Messages may change.

## Output and exit status

| Condition | Text (stdout / stderr) | JSON (stdout / stderr) | Exit |
| --- | --- | --- | --- |
| Complete, including unknown version order | Changes and total, or `No dependency changes.` / empty | Report with `complete: true` / empty | 0 |
| Incomplete correspondence, unsupported tools or unverified absence | `Comparison incomplete`, confirmed rows without a total / diagnostics | Report with `complete: false`, confirmed rows and diagnostics / empty | 1 |
| Git, parsing, encoding, limit or snapshot failure | Empty / error message | Empty / error message | 1 |
| Invalid arguments | Empty / error and usage | Empty / error and usage | 2 |

Reject invalid UTF-8 in reported paths, names and values. If a Git read, parsing, encoding or snapshot revalidation fails, leave stdout empty. Explain the error on stderr and return 1.

Invalid arguments include refs combined with `--staged`. Follow the [CLI conventions](cli.md) for usage errors. A write error returns 1 and may leave partial output. A closed pipe may cause SIGPIPE. Downgrades alone do not change the exit status.

## Breaking changes and migration

The switch to local comparison removed `review`, `sync` and `evidence`. Use `vee diff --staged` for local inspection. Replace any security gate with a separate scanner and policy check. The [previous review engine](https://github.com/gkzz/vee/tree/archive/review-engine-v1) remains available for reference.

The earlier v1 contract is already public. This is a one-time reset before the first stable release. Keeping the number 1 means it cannot identify the format by itself. No compatibility mode or dual output is planned.

- Replace `--format json` with `--json`. Remove `--format text`. Scripts that redirect stdout still need `--json` for JSON.
- Detect the new shape by `schemaVersion`. The old shape has `schema_version`. Reject unexpected shapes before processing rows.
- Replace `ecosystem` with `manager` and `go` with `gomod`. Replace `manifest` with `packageFile` and `name` with `depName`.
- Read the old npm `section` from each present side's `depType`. Read values from `before.value` and `after.value` only after checking for an absent side.
- Replace `kind` with `changeType` for operation filters and `versionChange` for direction. Rename `equal_precedence` to `equalPrecedence`. Revisit count checks because section moves count once and Go type-only changes now count.
- Migrate stable diagnostic codes while preserving their meanings.

| Previous code | New code |
| --- | --- |
| `non_regular_manifest` | `nonRegularManifest` |
| `ambiguous_manifest_move` | `ambiguousManifestMove` |
| `manifest_absence_unverified` | `manifestAbsenceUnverified` |
| `module_identity_changed` | `moduleIdentityChanged` |

Both diff modes now include [mise](mise.md) by default. The `mise` manager and `unsupportedMiseDeclaration` diagnostic can change counts and exit statuses even in v1. Update older readers before enabling [minimum version checks](mise.md#minimum-required-mise-version). They may reject the new `minimum` type even though the schema number stays the same.

This example selects downgrades in ungrouped declarations, including those that also change type. It runs `jq` only after a complete comparison.

```sh
report=$(vee diff --staged --json) &&
  printf '%s\n' "$report" | jq '.changes[] | select(.versionChange == "downgrade")'
```
