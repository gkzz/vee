# vee

[![Lint](https://github.com/gkzz/vee/actions/workflows/lint.yml/badge.svg)](https://github.com/gkzz/vee/actions/workflows/lint.yml)
[![Test](https://github.com/gkzz/vee/actions/workflows/test.yml/badge.svg)](https://github.com/gkzz/vee/actions/workflows/test.yml)

Review dependency upgrades, downgrades and other edits before committing or merging a pull request. vee compares declarations in local Git snapshots without network access.

## Install

[Install vee from source](docs/usage/getting-started.md#install) with Go 1.26 or later.

<a name="use"></a>

## Quickstart

In your Git project, compare staged changes against HEAD or review your branch since it diverged from `origin/main`. The branch comparison needs both refs and their history locally.

```sh
vee diff --staged
vee diff origin/main...HEAD
```

For example, staging a version bump for a fictional linter produces this output.

```text
package.json
  ↑ devDependencies:example-linter  1.0.0 → 1.1.0

1 changed requirement
```

`No dependency changes.` means the enabled checks found no changes. vee skips lockfiles by default. See [dependency coverage](docs/usage/dependency-coverage.md) to check what an update includes.

<a name="use-project-settings"></a>
<a name="check-a-proposed-settings-file"></a>
<a name="read-a-saved-report"></a>
<a name="migration"></a>

## Documentation

| I want to… | Read |
| --- | --- |
| Install vee and run a first check | [Getting started](docs/usage/getting-started.md) |
| Choose a command or flag | [Commands](docs/usage/commands.md) |
| Review pull requests in CI | [GitHub Actions](docs/usage/github-actions.md) |
| Check supported files and options | [Dependency coverage](docs/usage/dependency-coverage.md) and [settings examples](docs/usage/dependency-coverage.md#project-settings-examples) |
| Understand how vee compares dependencies | [Comparison rules](docs/usage/comparison-rules.md) |
| Read text, JSON or a job summary | [Output formats](docs/usage/output-formats.md) and [saved reports](docs/specs/show.md) |
| Decide which results I can use | [Exit codes and Action statuses](docs/usage/exit-codes.md) |
| Look up a known error | [Diagnostic codes and errors without codes](docs/usage/diagnostic-codes.md) |
| Investigate a failed or unexpected comparison | [Troubleshooting](docs/usage/troubleshooting.md#vee-diff) |
| Check a contract | [Specifications](docs/specs/README.md), [proposed settings](docs/specs/project-settings.md#check-a-proposed-settings-file) and [script migration](docs/specs/staged-diff.md#breaking-changes-and-migration) |
| Contribute to vee | [Development](docs/development/README.md) |

[Browse all documentation by task](docs/README.md).

## License

[MIT](LICENSE)
