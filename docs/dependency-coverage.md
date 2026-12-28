# What `vee diff` checks

Use this table to choose checks for a [staged comparison](specs/staged-diff.md) or a [revision comparison](specs/revision-diff.md). The defaults assume no flags or project settings.

| Input | What vee compares | How to enable it | JSON |
| --- | --- | --- | --- |
| [Go](specs/staged-diff.md) · `go.mod` | Direct and indirect `require` versions | Default | v1 |
| [npm](specs/package-json.md) · `package.json` | String values in `dependencies` and `devDependencies` | Default | v1 |
| [mise](specs/mise.md) · `mise.toml` and `.mise.toml` at any depth, plus root `.config/mise/config.toml` | Top-level `[tools]` requests, including supported tables with a `version` field | Default | v1 |
| Same mise files | Top-level `min_version` | `--mise-min-version` | v1 |
| [Fixed mise pair](specs/mise-lock.md) | `.config/mise/config.toml` and `.config/mise/mise.lock` | `--mise-lock` | v2 |
| Expanded mise pairs | Fixed pair plus root `mise.toml` or `.mise.toml` with `mise.lock` | `--mise-lock-expanded` | v3 |
| Selected nested mise pairs | Expanded pairs plus the config and lockfile in each selected directory | Repeat `--mise-lock-dir DIR` with `--mise-lock-expanded` | v4 |
| Same mise files | [Task tool versions](specs/mise-task-tools.md) in `tasks.<task>.tools` | `--mise-task-tools` | v5 |

Task checks always select v5. Otherwise, the lock options determine the report version for the entire comparison. You can combine `--mise-min-version` with any lock mode. [Project settings](specs/project-settings.md) can enable `min_version` and expanded lock checks when you pass `--config`.

## Why an update can show zero changes

For example, vee checks the Flutter request in `.config/flutter/mise.toml` by default. If only the adjacent lockfile changes, select the directory to see the locked version change.

```sh
vee diff main...HEAD --mise-lock-expanded --mise-lock-dir .config/flutter
```

In [vee-diff](../.github/actions/vee-diff/action.yml), replace `mise-lock: 'true'` with `mise-lock-expanded: 'true'`. The two lock modes are mutually exclusive. `mise-lock-dirs` requires expanded mode. List one directory per line. vee never searches for nested lockfiles recursively.

| Outside current CLI coverage | Examples |
| --- | --- |
| Go resolution and policy | `go.sum`, `go.work`, changes only to `replace` or `exclude` |
| Other package fields and lockfiles | `peerDependencies`, `optionalDependencies`, `packageManager`, pnpm overrides, `package-lock.json`, `pnpm-lock.yaml` |
| Other mise inputs | `.tool-versions`, `mise.local.toml`, inherited settings and unselected lockfiles |
| GitHub Actions | Workflow `uses` references and `actions.lock` |

The [pnpm research Action](specs/pnpm-roots.md) runs separately. Its results do not change the CLI report.

## Troubleshoot an empty report

| Observation | What to check |
| --- | --- |
| No JSON from `vee diff --json` | Check the exit status and stderr. A parse error can stop comparison before vee writes a report. In the Action, `skipped` means the command did not run. |
| `complete: false` | Read the diagnostics. The report can still contain confirmed changes. An incomplete comparison has no total. |
| Empty `changes` | Check `miseLock.updates` in v2 or `misePairs[].updates` in v3 and v4. For v5, use `scope.miseLock` to identify the lock mode and check the corresponding updates. [`vee show`](specs/show.md) displays grouped updates. |
| Complete report with no updates | The enabled checks found no changes. Compare the changed files and fields with the tables above. Check which options you enabled. |
| A supported change still seems missing | Verify the staged files or Git revision range. Share a minimal example and the flags you used in [#202](https://github.com/gkzz/vee/issues/202). |
