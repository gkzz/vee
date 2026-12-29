# What `vee diff` checks

Find your file below. Go, npm and top-level mise tool checks run by default. The same flags work [before a commit](../specs/staged-diff.md) and [when reviewing a branch](../specs/revision-diff.md). The table assumes no project settings.

| File or check | What vee compares | How to enable it | JSON format |
| --- | --- | --- | --- |
| [Go](../specs/staged-diff.md) · `go.mod` | Direct and indirect `require` versions | Default | v1 |
| [npm](../specs/package-json.md) · `package.json` | String values in `dependencies` and `devDependencies` | Default | v1 |
| [mise](../specs/mise.md) · `mise.toml` and `.mise.toml` at any depth, plus root `.config/mise/config.toml` | Top-level `[tools]` requests, including supported tables with a `version` field | Default | v1 |
| Same mise files | Top-level `min_version` | `--mise-min-version` | v1 |
| [Fixed mise pair](../specs/mise-lock.md) | `.config/mise/config.toml` and `.config/mise/mise.lock` | `--mise-lock` | v2 |
| Expanded mise pairs | Fixed pair plus root `mise.toml` or `.mise.toml` with `mise.lock` | `--mise-lock-expanded` | v3 |
| Selected nested mise pairs | Expanded pairs plus each selected directory’s pair, such as `apps/web/mise.toml` and `apps/web/mise.lock` | Repeat `--mise-lock-dir DIR` with `--mise-lock-expanded` | v4 |
| Same mise files | [Task tool versions](../specs/mise-task-tools.md) in `tasks.<task>.tools` | `--mise-task-tools` | v5 |

The [tool table](../specs/mise.md#tool-tables) form requires a string `version`. Changes to `minimum_release_age` alone do not count. See [version ordering](comparison-rules.md#matching-and-version-ordering) for ranges and aliases.

A mise pair consists of a configuration file and its lockfile. For example, the requested version in `mise.toml` might be `22` while the locked version in `mise.lock` is `22.1.0`. A [grouped update](../specs/mise-lock.md#scope-and-matching) counts changes to either or both once per tool in that pair.

Choose at most one lock mode. Only expanded mode accepts extra directories. [Task checks](../specs/mise-task-tools.md) compare each task separately without running it or assigning locks to it.

Task checks always select v5, even for an empty report. Otherwise, the lock options determine the report version for the entire comparison. You can combine `--mise-min-version` with any lock mode.

vee does not resolve the build graph or assess upgrade safety.

## Project settings examples

The default comparison needs no file. To share checks, copy one of these files to `.veerc.json` at the repository root and commit it.

| Example file | Checks added with `--config` |
| --- | --- |
| [Minimum version](examples/project-settings/minimum-version/.veerc.json) | Top-level `min_version` |
| [Lockfiles](examples/project-settings/lockfiles/.veerc.json) | Expanded lock scope, including lock-only updates in the fixed and root pairs |
| [Both](examples/project-settings/minimum-version-and-lockfiles/.veerc.json) | `min_version` and expanded locks |

Only `--config` reads the file. Staged comparisons use HEAD. Revision comparisons use the merge base, so settings added in a PR do not apply to that review. See [selection, precedence and validation](../specs/project-settings.md).

| Goal | Example | Command | With `--json` |
| --- | --- | --- | --- |
| Compare declarations | None | `vee diff --staged` | v1 |
| Include `min_version` | Minimum version | `vee diff --staged --config` | v1 |
| Include lockfiles | Lockfiles | `vee diff --staged --config` | v3 |
| Include both checks | Both | `vee diff --staged --config` or `vee diff origin/main...HEAD --config` | v3 |
| Keep `min_version` but limit locks to the fixed pair | Both | `vee diff --staged --config --mise-lock` | v2 |
| Add a monorepo directory | Both | `vee diff --staged --config --mise-lock-expanded --mise-lock-dir apps/web` | v4 |
| Include task tools | Both | `vee diff --staged --config --mise-task-tools` | v5 |

Flags override settings per feature. The file supports only `minVersion` and `lockfile`. Selected directories and task tools require explicit CLI options. In [GitHub Actions](github-actions.md#selecting-mise-checks), use the action inputs for all checks.

<a id="why-an-update-can-show-zero-changes"></a>

## Coverage limits

For example, vee checks the Flutter request in `.config/flutter/mise.toml` by default. If only the adjacent lockfile changes, select the directory to see the locked version change.

Replace `main` with your base branch if needed.

```sh
vee diff main...HEAD --mise-lock-expanded --mise-lock-dir .config/flutter
```

vee never searches for nested lockfiles recursively. For the corresponding Action inputs, see [Selecting mise checks](github-actions.md#selecting-mise-checks).

| Outside current CLI coverage | Examples |
| --- | --- |
| Go resolution and policy | `go.sum`, `go.work`, changes only to `replace` or `exclude` |
| Other package fields and lockfiles | `peerDependencies`, `optionalDependencies`, `packageManager`, pnpm overrides, `package-lock.json`, `pnpm-lock.yaml` |
| Other mise inputs | `.tool-versions`, `mise.local.toml`, inherited settings and unselected lockfiles |
| GitHub Actions | Workflow `uses` references and `actions.lock` |

The [pnpm research Action](../specs/pnpm-roots.md) runs separately. Its results do not change the CLI report.

[Investigate an unexpected result](troubleshooting.md#unexpected-results) if a supported update is missing.
