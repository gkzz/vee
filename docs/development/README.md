# Development workflow

The [contributor guides](contributing/README.md) explain [key concepts](contributing/key-concepts.md) and [where to make your first change](contributing/first-contribution.md).

Start with [AGENTS.md](../../AGENTS.md) and the [specification index](../specs/README.md). Use the [TDD workflow](tdd.md) for behavior changes and the [writing guide](writing.md) for documentation. Place acceptance criteria beside the authoritative contract. State the contract's scope, inputs and observable outputs. Describe failure cases, side effects and verification conditions.

## Checks available now

From the repository root, run `git diff --check` for unstaged tracked changes. Run `git diff --cached --check` for staged changes. Review whitespace in new untracked files directly. Check relative links and heading targets, and review examples and technical claims using the [writing guide](writing.md#review-checklist). Report each check with its observed result and any limits.

## GitHub Actions lockfile

Use full release tags for external actions. Install the [GitHub CLI extension](https://github.com/github/gh-actions-lock) with `gh extension install github/gh-actions-lock --pin v0.5.1`. After adding a workflow or changing an action, run `gh actions-lock` from the repository root. Review the resolved commits in [actions.lock](../../.github/workflows/actions.lock) and commit it with the workflow changes.

Run `gh actions-lock --verify-local` for offline coverage or `gh actions-lock --verify` for the [CI check](../../.github/workflows/verify-lockfile.yml) with GitHub access. Review local composite actions separately because the tool cannot follow their steps.

## Documentation tooling

Install Make and [mise](https://mise.jdx.dev/). Check the required mise version in the [project config](../../.config/mise/config.toml). Review that config, then run these commands from the repository root:

```sh
mise trust .config/mise/config.toml
make install
make install-apply
make docs-lint
```

`make install` previews setup. Make delegates the dependency install and lint tasks to mise. The [mise lockfile](../../.config/mise/mise.lock) records tool downloads, and [pnpm-lock.yaml](../../pnpm-lock.yaml) pins the documentation dependencies.

- Run `make tasks` to list mise tasks and `make versions` to show the installed versions.

Run `make docs-lint` from the repository root to repeat the [CI checks](../../.github/workflows/lint.yml) locally. The documentation setup installs Node.js, pnpm and Go. The Go helper uses only the standard library.

- The [diagnostic check](../../utils/docs-lint/main.go) reads literal codes from explicit `ComparisonIssue` constructors in production Go files under `internal/`. Keep the [code table](../usage/diagnostics.md#diagnostic-codes) in sync. Update the extractor if you change how producers construct issues.
- The [Markdown checker](../../utils/docs-lint/check.mjs) checks relative paths, Markdown heading fragments and explicit anchors in tracked and non-ignored new Markdown files. It uses the pinned parse5 parser for HTML IDs and anchor names. It skips external URLs.
- The pinned Mermaid parser checks fenced diagrams. Preview layout separately on GitHub.
- The same target runs [Go extractor tests](../../utils/docs-lint/main_test.go), [Markdown and Mermaid tests](../../utils/docs-lint/check.test.mjs) and textlint. Fix the reported file and line, then rerun the target.
- See the `lint:docs` script in [package.json](../../package.json) for the lint scope and the [textlint config](../../.config/textlint/.textlintrc.json) for the rules.
- Run `mise lock` after changing tool pins, and `mise exec -- pnpm install --lockfile-only` after changing documentation dependencies. Verify setup again with `make install-apply`.

## Go checks

Run `go test ./...` and `go vet ./...` from the repository root. The tests use temporary Git repositories and local fixtures. With the Go dependencies already cached, set `GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off` to prevent dependency and toolchain downloads during the checks.
