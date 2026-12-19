# Compare staged dependency declarations

**Approved** · [Discussion #89](https://github.com/gkzz/vee/discussions/89) with the [clarification on completeness](https://github.com/gkzz/vee/discussions/89#discussioncomment-20425241).

Run `vee diff --staged` to compare dependency declarations in HEAD and the selected Git index. The report covers Go `require` entries in `go.mod` and [npm declarations in package.json](package-json.md).

Follow the [Git snapshot rules](git-snapshot.md), including alternate indexes and intent-to-add entries. Ignore unstaged edits. The command makes no network requests, installs no packages and writes nothing to the repository.

## Acceptance criteria

- Group terminal output by manifest path. Sort paths and modules in ascending order. Count each changed declaration once.
- Show `+` or `-` and the available version only when the opposite declaration is absent. For a version change show both strings. For Go, use Go semantic version order for upgrades and downgrades. Label distinct strings with equal precedence or unknown ordering without assigning a direction.
- Follow [manifest correspondence](git-snapshot.md#manifest-correspondence). For Go, a unique move alone contributes no changes. Skip all transitions for ambiguous moves, changed module identities, nonregular manifests and paths where an ancestor prevents proving absence.
- A workspace, replacement or exclusion alone does not prevent declaration comparison. The result says nothing about build selection or upgrade safety.
- Recheck HEAD and relevant index entries before printing. Discard stale results and ask the developer to retry if the snapshot changes or the second read fails.

## JSON output

**Approved** · [Discussion #93](https://github.com/gkzz/vee/discussions/93).

Run `vee diff --staged --format json` for one JSON object followed by a newline. The default and `--format text` use the terminal format.

- Set `schema_version` to the integer `1`. Always include the arrays `changes` and `diagnostics`, even when empty. Omit `total`.
- Sort confirmed changes by repository-relative `manifest` path and module `name`. Use the destination path for a move. For Go rows, set `ecosystem` to `go`. For npm rows, follow the [section and ordering rules](package-json.md#changes-and-output).
- Include both version strings, `before` and `after`. Use `null` only for an absent declaration. Set `kind` to `added`, `removed`, `upgrade`, `downgrade`, `equal_precedence` or `unknown`.
- Set `complete` to true if there are no diagnostics. Unknown version order alone leaves the comparison complete.
- On incomplete comparisons, set `complete` to false and return 1. Omit changes for affected paths and keep confirmed changes from other paths. Write diagnostics only in JSON.
- Reject invalid UTF-8 in any path, module name or version in the report. Git, parsing, encoding and revalidation failures leave stdout empty. Explain the failure on stderr and return 1.

### Diagnostics

Report every detected problem, even when several affect the same path. Sort by `manifest` path. A missing diagnostic does not prove that a problem is absent.

| Stable `code` | Meaning |
| --- | --- |
| `ambiguous_manifest_move` | vee cannot match the source and destination. |
| `non_regular_manifest` | The manifest is not a regular file. |
| `manifest_absence_unverified` | An ancestor prevents confirmation of absence. |
| `module_identity_changed` | The module identity changed at the same path. |

Each diagnostic includes `manifest`, `code` and a human-readable `message`. Removing a code, renaming it or changing its meaning breaks compatibility. Messages may change. Consumers must handle new codes.

## Output and exit status

| Condition | Terminal output | Exit |
| --- | --- | --- |
| Complete, including unknown ordering | Print changes and a total, or `No dependency changes.` | 0 |
| Incomplete correspondence or unverified absence | Mark stdout with `Comparison incomplete`, keep confirmed rows without a total and explain the limitation on stderr | 1 |
| Git read, manifest parse or revalidation failure | Print a diagnostic on stderr without a summary | 1 |
| Invalid staged arguments, including refs combined with `--staged` | Print usage on stderr | 2 |

Both formats use the same exit codes. A write error returns 1 and may leave partial output. A closed pipe may cause SIGPIPE to end the process. Downgrades alone do not change the exit status.
