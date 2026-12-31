# What `vee diff` checks

By default, vee checks Go requirements, npm dependencies and top-level mise tools. It skips all lockfiles. These defaults apply to both [staged changes](../specs/staged-diff.md) and [committed changes](../specs/revision-diff.md).

| Input | What vee compares | How to enable it | JSON |
| --- | --- | --- | --- |
| [Go](../specs/staged-diff.md) · `go.mod` | Direct and indirect `require` versions | Default | v1 |
| [npm](../specs/package-json.md) · `package.json` | String values in `dependencies` and `devDependencies` | Default | v1 |
| [mise](../specs/mise.md) · `mise.toml` and `.mise.toml` at any depth, plus root `.config/mise/config.toml` | Top-level `[tools]` requests, including supported tables with a `version` field | Default | v1 |
| Same mise files | Top-level `min_version` | `--mise-min-version` | v1 |
| [Fixed mise pair](../specs/mise-lock.md) | `.config/mise/config.toml` and `.config/mise/mise.lock` | `--mise-lock` | v2 |
| Expanded mise pairs | Fixed pair plus root `mise.toml` or `.mise.toml` with `mise.lock` | `--mise-lock-expanded` | v3 |
| Selected nested mise pairs | Expanded pairs plus the config and lockfile in each selected directory | Repeat `--mise-lock-dir DIR` with `--mise-lock-expanded` | v4 |
| Same mise files | [Task tool versions](../specs/mise-task-tools.md) in `tasks.<task>.tools` | `--mise-task-tools` | v5 |
| [Custom managers](../specs/custom-managers.md) | Versions captured from matching files with `customManagers` in baseline settings | `--config` | Text only |
| [GitHub Actions](../specs/workflow-actions.md) | Literal step references | `--github-actions` | Pending v6 |
| [Dockerfiles](../specs/dockerfile.md) | Literal base images | `--dockerfile` | Pending v6 |

Use text output for workflow steps and base images. Until the [v6 transition](../specs/report-scope-v6.md), selecting either check with `--json` fails without a report, even when there are no changes.

Custom manager comparisons also require text output, even when there are no version changes. JSON v6 support and replay are tracked by [#366](https://github.com/gkzz/vee/issues/366).

Try the offline examples for [a workflow step update](commands.md#review-a-github-actions-update-offline) and [a Dockerfile and mise update](commands.md#review-a-dockerfile-and-mise-together).

The [tool table](../specs/mise.md#tool-tables) form requires a string `version`. Changes to `minimum_release_age` alone do not count. See [version ordering](comparison-rules.md#matching-and-version-ordering) for ranges and aliases.

Choose at most one lock mode. Add directories only in expanded mode. Lock checks group top-level requests with locked versions. [Task checks](../specs/mise-task-tools.md) compare each task separately without running it or assigning locks to it.

Task checks always select v5, even for an empty report. Otherwise, the lock options determine the report version for the entire comparison. You can combine `--mise-min-version` with any lock mode.

vee does not resolve the build graph or assess upgrade safety.

## Project settings examples

For a single review, use a flag. For example, if only `min_version` changed, run `vee diff --staged --mise-min-version` to include it.

To share checks across reviews, copy an example to `.veerc.json` at the repository root and commit it. Add `--config` each time you want to use it.

| Example file | Checks added with `--config` |
| --- | --- |
| [Minimum version](examples/project-settings/minimum-version/.veerc.json) | Top-level `min_version` |
| [Lockfiles](examples/project-settings/lockfiles/.veerc.json) | Expanded lock scope, including lock-only updates in the fixed and root pairs |
| [Both](examples/project-settings/minimum-version-and-lockfiles/.veerc.json) | `min_version` and expanded locks |

To require a specific file, run `vee diff origin/main...HEAD --config-path .config/vee/config.json`. Use the same path in the [Action](github-actions.md) with `config-path`. For example, these settings include task tools and add the `apps/web` lockfile pair to the expanded checks.

```json
{
  "managers": {
    "mise": {
      "taskTools": { "enabled": true },
      "lockfile": { "enabled": true, "directories": ["apps/web"] }
    }
  }
}
```

See [check selection](../specs/project-settings.md#check-selection) for all keys. Staging the file or adding it in a pull request does not change that review. With `--config`, vee reads settings from the [starting commit](comparison-rules.md#choose-what-to-compare). See [how to review a settings change](#review-a-settings-change).

| Goal | Example | Command | With `--json` |
| --- | --- | --- | --- |
| Compare declarations | None | `vee diff --staged` | v1 |
| Include `min_version` | Minimum version | `vee diff --staged --config` | v1 |
| Include lockfiles | Lockfiles | `vee diff --staged --config` | v3 |
| Include both checks | Both | `vee diff --staged --config` or `vee diff origin/main...HEAD --config` | v3 |
| Keep `min_version` but limit locks to the fixed pair | Both | `vee diff --staged --config --mise-lock` | v2 |
| Add a monorepo directory | Both | `vee diff --staged --config --mise-lock-expanded --mise-lock-dir apps/web` | v4 |
| Include task tools | Both | `vee diff --staged --config --mise-task-tools` | v5 |

Explicit flags override individual settings. For example, `--mise-lock` selects the fixed pair and ignores configured directories. With `--mise-lock-expanded`, explicit `--mise-lock-dir` values replace the configured list.

### Review a settings change

Suppose a pull request keeps the `min_version` check but turns off lockfile checks. With the proposed file committed at `HEAD`, [validate the settings](../specs/project-settings.md#check-a-proposed-settings-file) first.

```sh
vee diff HEAD...HEAD --config
```

Check the exit status and stderr. A missing file also passes with `--config`. Use `vee diff HEAD...HEAD --config-path .config/vee/config.json` to require a specific file. Comparing a commit with itself cannot show which updates would disappear.

Now compare the same pull request twice. Assume the merge base enables both checks.

```sh
# Review the pull request with the existing settings.
vee diff origin/main...HEAD --config

# Model the proposed checks with explicit flags.
vee diff origin/main...HEAD --mise-min-version
```

The second command omits `--config` so the existing settings cannot turn locks back on. A lock-only update visible in the first review would disappear in the second. Check both comparisons for incomplete results before drawing conclusions. Keep the first review when deciding whether to merge.

<a id="why-an-update-can-show-zero-changes"></a>

## Coverage limits

For example, vee checks the Flutter request in `.config/flutter/mise.toml` by default. If only the adjacent lockfile changes, select the directory to see the locked version change.

```sh
vee diff main...HEAD --mise-lock-expanded --mise-lock-dir .config/flutter
```

vee never searches for nested lockfiles recursively. For the corresponding Action inputs, see [Selecting mise checks](github-actions.md#selecting-mise-checks).

| Outside current CLI coverage | Examples |
| --- | --- |
| Go resolution and policy | `go.sum`, `go.work`, changes only to `replace` or `exclude` |
| Other package fields and lockfiles | `peerDependencies`, `optionalDependencies`, `packageManager`, pnpm overrides, `package-lock.json`, `pnpm-lock.yaml` |
| Other mise inputs | `.tool-versions`, `mise.local.toml`, inherited settings and unselected lockfiles |
| GitHub Actions | Local actions, reusable workflows, Docker steps and `actions.lock` |

The [pnpm research Action](../specs/pnpm-roots.md) runs separately. Its results do not change the CLI report.

[Investigate an unexpected result](troubleshooting.md#unexpected-results) if a supported update is missing.
