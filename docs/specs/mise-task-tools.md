# Compare tool versions in mise tasks

**Approved** scope in [Discussion #287](https://github.com/gkzz/vee/discussions/287#discussioncomment-20800254). [Issue #290](https://github.com/gkzz/vee/issues/290) defines the wire format for [CLI task comparison](https://github.com/gkzz/vee/issues/291).

The version selection and legacy replay rules here apply until the [v6 switch](report-scope-v6.md#migration-checks). See [v6 replay](show.md#json-v6-replay) for the mapping after migration.

## Selection and identity

Pass `--mise-task-tools` to staged or revision comparisons to include `tasks.<task>.tools` in the [same configuration files](mise.md) as top-level tools. Follow the [CLI rules](cli.md) for boolean options. Only this flag enables task comparison. Without it, preserve existing output and v1–v4 validation.

Match by configuration path, exact decoded task key and tool name. Keep case and punctuation. A rename removes the old declaration and adds another. Never combine task requests with top-level requests or lock updates. Never run tasks or mise, expand templates or infer inheritance.

```toml
[tasks."test:install".tools]
node = { version = "24.24.0", minimum_release_age = "14d" }
```

Reuse the [tool table rules](mise.md#tool-tables) for literal strings and inline requests. Both scopes compare the declared string and ignore policy-only edits. Require a string `version` and allow only an optional string `minimum_release_age` alongside it. Reject other shapes as unsupported.

## Partial comparisons

Apply these rules only with `--mise-task-tools`. Check both snapshots of each compared file, even when an unsupported value stays unchanged. Combine exclusions from both sides before matching. Never turn a transition to or from an unsupported value into an addition or removal.

| Input on either side | Exclude on both sides | Keep when independently comparable |
| --- | --- | --- |
| Unsupported top-level tool array or table | All top-level rows in that file, including `min_version`. Mark its affected lock pair incomplete. | Task updates in that file |
| Invalid enabled `min_version` | Only the `minimum` row | Tool requests, lock updates and tasks |
| Unsupported task request | Only that task and tool identity | Other tools in the same task, other tasks and all top-level checks |
| A task's `tools` value is not a table | All tools in that task | Other tasks, top-level tools, `min_version` and grouped lock updates |
| Nonregular configuration or unverified absence | All declarations at that path, including tasks | Confirmed changes at other paths |

Keep the [existing diagnostics and fatal errors](mise.md#unsupported-declarations) for top-level and file failures. Malformed TOML still stops comparison with exit 1 and empty stdout. A missing task or absent `tools` key contributes no requests.

Emit `miseTaskToolsUnsupported` once per excluded task request or once for the whole unsupported container. A container error takes precedence over individual requests in that task. Use the configuration path and identify the task and, when known, the tool. Never echo unsupported values. Order task diagnostics by path, task and tool.

The combined messages for `miseTaskToolsUnsupported` can use up to 32 MiB per comparison, counted in UTF-8 bytes before JSON encoding. If the next message would exceed this limit, stop with exit 1, explain the limit on stderr and leave stdout empty.

### Acceptance cases

- With an unsupported top-level Go array, update Node.js in `test:install` from `24.22.3` to `24.24.0`. Expect one confirmed task change and `unsupportedMiseDeclaration`.
- Pair a bad task request with a valid change in each independent scope from the table. Repeat with a bad container and an independent grouped lock update.
- Test both transition directions and unchanged unsupported values in a changed file. For each partial result, check the diagnostic, `complete: false`, confirmed changes, no total and exit 1 in direct output and replay.

## JSON v5

Always emit v5 for task comparison, including empty results. This example shows the required common fields with no optional lock checks.

```json
{
  "schemaVersion": 5,
  "scope": {
    "miseTaskTools": true,
    "miseMinVersion": false,
    "miseLock": "off"
  },
  "complete": true,
  "changes": [],
  "diagnostics": []
}
```

The [v1 core](staged-diff.md#json-v1) always covers Go requirements, npm production and development dependencies and top-level mise tools. Require all three scope fields. Record effective options after [project settings](project-settings.md) and flag precedence. Require literal `true` for `miseTaskTools`. Allow either boolean for `miseMinVersion` in every mode. Reject rows with `depType` set to `minimum` when `miseMinVersion` is false.

| Effective lock selection | `scope.miseLock` | Required extra top-level fields | Validation |
| --- | --- | --- | --- |
| None | `"off"` | None | v1 |
| `--mise-lock` | `"fixed"` | `miseLock` | v2 |
| Expanded without directories | `"expanded"` | `misePairs` | v3 |
| Expanded with explicit directories | `"expanded"` | `misePairs`, `miseLockDirs` | v4 |

Apply the corresponding [lock rules](mise-lock.md) to the lock payload. Reject fields from incompatible modes, null arrays, unknown modes and empty directory selections. The presence of `miseLockDirs` selects v4 directory validation. A task change counts as path evidence for missing-directory checks.

### Output size

Before writing either format, check that the complete v5 JSON fits the [replay limit](show.md#input) of 32 MiB, including JSON escaping, separators and the final newline. Count repeated names on every row. Allow exactly 32 MiB. On overflow, exit 1 with empty stdout and explain the limit on stderr. Keep v1–v4 output unchanged.

### Diagnostic consistency

For v5 only, apply the following rules. Require `complete` to be true exactly when `diagnostics` is empty. Check codes and paths without parsing messages.

| Condition | Reader decision |
| --- | --- |
| `unsupportedMiseMinVersion` with `miseMinVersion: false` | Reject. |
| `miseLockIncomplete` without a matching incomplete lock | Reject, including when lock checks are off. |
| `miseLockDirectoryMissing` without a matching selected directory | Reject. |
| Incomplete lock with only `miseTaskToolsUnsupported` or `unsupportedMiseMinVersion`, or both | Reject even at the same configuration path. |
| Incomplete lock with a matching lock diagnostic | Accept with or without a task diagnostic. |
| Available lock with a task diagnostic | Accept and retain confirmed updates. |
| Task diagnostic below a directory reported missing | Reject. The configuration existed in at least one snapshot. Accept an independent sibling path. |
| Unknown diagnostic code | Accept in an otherwise valid report. It does not prove file existence. |

Each incomplete lock needs a diagnostic at its lock or configuration path. Use the fixed configuration path `.config/mise/config.toml` in fixed mode and the recorded `configPaths` in expanded mode. An unknown code at a matching path can explain an incomplete lock. Directory, task and `min_version` diagnostics never explain an incomplete lock.

### Task change example

```json
{
  "manager": "mise",
  "packageFile": "mise.toml",
  "task": "test:install",
  "depName": "node",
  "before": {"depType": "taskTools", "value": "24.22.3"},
  "after": {"depType": "taskTools", "value": "24.24.0"},
  "changeType": "modified",
  "versionChange": "upgrade"
}
```

Require a string `task` exactly on mise rows with `taskTools` on every present side. Reject mixed types and duplicate task identities. Use existing mise classifications and null sides for additions and removals. Append task rows after existing rows, sorted by path, task and tool. Count each once. In text and offline replay, start a separate heading for task rows after grouped updates. Show the configuration path without a lockfile under that heading.

### Identity checks

```toml
[tasks."build:web".tools]
node = "22"

[tasks.build.tools]
"web:node" = "24"
```

- Change both requests. Keep two rows even though joining the names with a colon gives the same string. In direct text and replay, show the path and quote task and tool names separately.
- Across snapshots, match `build` and `"build"` as the same decoded key. Keep `Build` distinct. Preserve punctuation in quoted keys.
- Repeat the same task and tool in another file and the same tool at top level. Verify stable lexical order by path, task and tool for task rows. Reject a duplicate full task identity in JSON.

## Reader and acceptance checks

Follow the [v5 replay contract](show.md#json-v5-replay). Readers limited to v1–v4 must reject v5. Keep unknown fields and diagnostic codes forward compatible. Render enabled checks even on empty results, including whether vee checked `min_version`, lock mode and selected directories. Show task keys alongside tools and values. Escape control characters.

- Compare both directions in staged and revision modes. Test additions, removals, renames and one tool in two tasks and at top level.
- Exercise every lock selection with both values of `miseMinVersion`. Include empty reports, grouped updates and task changes for the same tool.
- Replay from file and stdin without Git. Match direct text, diagnostics and exit status. Expect exit 0 for complete results and exit 1 without a total for partial results.
- Reject contradictory scope, malformed task rows and invalid lock payloads with empty stdout, an error on stderr and exit 1. Replay existing v1–v4 fixtures unchanged.
