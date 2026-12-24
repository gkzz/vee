# Development workflow

Start with [AGENTS.md](../AGENTS.md) and the [specification index](specs/README.md). Use the [TDD workflow](tdd.md) for behavior changes and the [writing guide](writing.md) for documentation. Place acceptance criteria beside the authoritative contract. State the contract's scope, inputs and observable outputs. Describe failure cases, side effects and verification conditions.

## Checks available now

From the repository root, run `git diff --check` for unstaged tracked changes. Run `git diff --cached --check` for staged changes. Review whitespace in new untracked files directly. Check relative links and heading targets, and review examples and technical claims using the [writing guide](writing.md#review-checklist). Report each check with its observed result and any limits.

Use the [lint workflow](../.github/workflows/lint.yml) and [test workflow](../.github/workflows/test.yml) to check the CI commands. For changes to automation, run the relevant [offline adapter tests](testing.md#choosing-the-comparison-range), [PR labeler tests](testing.md#pr-labeler) and [release candidate checks](testing.md#release-candidate-checks).

## Documentation tooling

Install Make and [mise](https://mise.jdx.dev/). Check the required mise version in the [project config](../.config/mise/config.toml). Review that config, then run these commands from the repository root:

```sh
mise trust .config/mise/config.toml
make install
make install-apply
make docs-lint
```

`make install` previews setup. Make delegates the dependency install and lint tasks to mise. The [mise lockfile](../.config/mise/mise.lock) records tool downloads, and [pnpm-lock.yaml](../pnpm-lock.yaml) pins the textlint dependencies.

- Run `make tasks` to list mise tasks and `make versions` to show the installed versions.
- See the `lint:docs` script in [package.json](../package.json) for the lint scope and the [textlint config](../.config/textlint/.textlintrc.json) for the rules.
- Fix textlint findings by hand, then rerun `make docs-lint`.
- Run `mise lock` after changing tool pins, and `mise exec -- pnpm install --lockfile-only` after changing documentation dependencies. Verify setup again with `make install-apply`.

## Go checks

Run `gofmt -l cmd internal`, `go test ./...` and `go vet ./...` from the repository root. Expect no filenames from `gofmt`. The tests use temporary Git repositories and local fixtures. With the Go dependencies already cached, set `GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off` to prevent dependency and toolchain downloads during the checks.
