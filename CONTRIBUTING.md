# Contributing to vee

New to the codebase? Explore the [contributor guides](docs/development/contributing/README.md) or [find where to make your first change](docs/development/contributing/first-contribution.md).

Follow the [writing guide](docs/development/writing.md) for discussions, issues, pull requests and documentation.

## Report an issue

Search the [existing issues](https://github.com/gkzz/vee/issues) before opening one. For a bug report, include the vee revision, your Go and Git versions, a minimal example, and the expected and actual results. Use synthetic or sanitized manifests.

## Documentation lifecycle

Use the [discussion guide](docs/development/discussions.md) to propose changes, record decisions and close discussions. Keep proposals in GitHub Discussions. Record approved specifications in `docs/specs/` and significant accepted decisions in `docs/development/adr/`.

Use [GitHub Issues](https://github.com/gkzz/vee/issues) for implementation tasks, feature requests and bugs. Write or update the specification on the working branch before implementing behavior, then merge the specification, implementation, and tests together. Keep design approval distinct from implementation and verification status.

## Prepare and verify a change

1. Create a working branch from `main`.
2. Follow the [development guide](docs/development/README.md) for setup. For behavior changes, read the [specifications](docs/specs/README.md) and follow the [TDD workflow](docs/development/tdd.md). If the behavior is not agreed yet, start with a Discussion and settle the design before implementation.
3. Run `go test ./...` and `go vet ./...` for Go changes. Run `make docs-lint` for documentation changes. Keep tests independent of live services where possible.

## Commit messages

Write commit messages in English and follow [Conventional Commits 1.0.0](https://www.conventionalcommits.org/en/v1.0.0/).

```text
<type>[(<scope>)][!]: <description>
```

- Use `feat` for a feature and `fix` for a bug fix. Use types such as `docs`, `test`, `refactor`, `ci`, and `chore` for other changes.
- Add an optional scope, such as `diff` or `cli`, when it helps identify the affected area. Start the description with a verb.
- Leave a blank line before an optional body or footer. Use the body to explain why the change is needed.
- Mark a breaking change with `!` before the colon or a `BREAKING CHANGE:` footer. Explain the impact and migration steps.

```text
feat(diff): compare local revisions
fix(diff): reject duplicate requirements
ci: run Go tests on Linux and macOS
```

## Open a pull request

Open a pull request against `main`. Write the title in English using the same Conventional Commits format. Choose the type and description from the full change relative to the base branch. For a breaking change, mark the PR title with `!` and describe the migration in the body. Use the same title format for a squash commit.

```text
fix(diff): preserve staged scope across Git settings
feat(cli)!: change diff exit statuses
```

Use the [pull request template](.github/pull_request_template.md) for the body. Explain the motivation, summarize the change, and report local and CI results. Note checks that did not run and link any related issue.
