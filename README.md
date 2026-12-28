# vee

[![Lint](https://github.com/gkzz/vee/actions/workflows/lint.yml/badge.svg)](https://github.com/gkzz/vee/actions/workflows/lint.yml)
[![Test](https://github.com/gkzz/vee/actions/workflows/test.yml/badge.svg)](https://github.com/gkzz/vee/actions/workflows/test.yml)

Review dependency upgrades, downgrades and other edits before committing or merging a pull request. vee compares declarations in local Git snapshots without network access.

## Install

From the root of this repository, run the following command with Go 1.26 or later. Add your Go binary directory to `PATH`.

```sh
go install ./cmd/vee
```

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

`No dependency changes.` means the enabled checks found no changes. vee skips lockfiles by default. See [dependency coverage](docs/dependency-coverage.md) to check what an update includes.

<a name="use-project-settings"></a>
<a name="check-a-proposed-settings-file"></a>
<a name="read-a-saved-report"></a>
<a name="migration"></a>

## Documentation

- [Review pull requests with GitHub Actions](docs/github-actions.md)
- [Choose a project settings example](docs/dependency-coverage.md#project-settings-examples) and [check proposed settings](docs/specs/project-settings.md#check-a-proposed-settings-file)
- [Read a saved report](docs/specs/show.md) or [migrate scripts](docs/specs/staged-diff.md#breaking-changes-and-migration)
- [Browse all documentation](docs/README.md)

## License

[MIT](LICENSE)
