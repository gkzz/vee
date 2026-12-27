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

The lock options determine the report version for the entire comparison. You can combine `--mise-min-version` with any lock mode. [Project settings](specs/project-settings.md) can enable `min_version` and expanded lock checks when you pass `--config`.

## Why an update can show zero changes

For example, vee checks the Flutter request in `.config/flutter/mise.toml` by default. If only the adjacent lockfile changes, select the directory to see the locked version change.

```sh
vee diff main...HEAD --mise-lock-expanded --mise-lock-dir .config/flutter
```

In [vee-diff](../.github/actions/vee-diff/action.yml), set `mise-lock-expanded` to `'true'` and list one directory per line in `mise-lock-dirs`. Nested lockfiles are never discovered recursively.

| Outside current CLI coverage | Examples |
| --- | --- |
| Go resolution and policy | `go.sum`, `go.work`, changes only to `replace` or `exclude` |
| Other package fields and lockfiles | `peerDependencies`, `optionalDependencies`, `packageManager`, pnpm overrides, `package-lock.json`, `pnpm-lock.yaml` |
| mise task tools | `tasks.<task>.tools` has an [approved design](https://github.com/gkzz/vee/discussions/287) and [pending implementation](https://github.com/gkzz/vee/issues/289). |
| Other mise inputs | `.tool-versions`, `mise.local.toml`, inherited settings and unselected lockfiles |
| GitHub Actions | Workflow `uses` references and `actions.lock` |

The [pnpm research Action](specs/pnpm-roots.md) runs separately. Its results do not change the CLI report.

## Check a saved report

Check the exit status and `complete` before counting changes. An unsupported mise tool declaration can make a comparison incomplete. Review the diagnostics and any confirmed changes. Invalid manifests can also stop comparison before a report is available.

A complete report can contain grouped tool updates even when `changes` is empty. Check `miseLock.updates` in v2 or `misePairs[].updates` in v3 and v4, or use [`vee show`](specs/show.md) to read the report.
