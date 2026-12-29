# vee

[![Lint](https://github.com/gkzz/vee/actions/workflows/lint.yml/badge.svg)](https://github.com/gkzz/vee/actions/workflows/lint.yml)
[![Test](https://github.com/gkzz/vee/actions/workflows/test.yml/badge.svg)](https://github.com/gkzz/vee/actions/workflows/test.yml)

Review dependency upgrades, downgrades and other edits before committing or merging a pull request. vee compares dependency entries using local Git data without network access.

## Install

[Install vee from source](docs/usage/getting-started.md#install) with Go 1.26 or later.

<a name="use"></a>

## Quickstart

[Try a sample upgrade in a temporary repository](docs/usage/getting-started.md#run-your-first-comparison). In your Git project, choose the command for your task. Replace `main` and `feature` with local branch names. For a branch comparison, you need enough local history to find where the branches diverged.

```sh
# Review changes staged with git add before committing
vee diff --staged

# Review dependency changes introduced by a branch since it diverged from main
vee diff main...feature

# Save a JSON report. Choose a new filename to avoid overwriting an existing report.
vee diff main...feature --json > report.json

# Read the saved report
vee show report.json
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
| Install vee and run my first comparison | [Getting started](docs/usage/getting-started.md) |
| Find a command or flag | [Commands](docs/usage/commands.md) |
| Understand CLI output and exit codes | [Outputs](docs/usage/outputs.md) |
| Look up an error or diagnostic code | [Diagnostics](docs/usage/diagnostics.md) |
| Investigate and resolve a problem | [Troubleshooting](docs/usage/troubleshooting.md#find-your-symptom) |
| Review pull requests in CI | [GitHub Actions](docs/usage/github-actions.md) |
| Check supported dependencies | [Dependency coverage](docs/usage/dependency-coverage.md) |
| Understand how comparisons work | [Comparison rules](docs/usage/comparison-rules.md) |
| Check a contract | [Specifications](docs/specs/README.md), [proposed settings](docs/specs/project-settings.md#check-a-proposed-settings-file) and [script migration](docs/specs/staged-diff.md#breaking-changes-and-migration) |
| Contribute to vee | [Development](docs/development/README.md) |

[Browse all documentation by task](docs/README.md).

## License

[MIT](LICENSE)
