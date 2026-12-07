# Development workflow

Start with [AGENTS.md](../AGENTS.md) and the [specification index](specs/README.md). Use the [TDD workflow](tdd.md) for behavior changes and the [writing guide](writing.md) for documentation. Place acceptance criteria beside the authoritative contract. When drafting a contract, state its scope, inputs, observable outputs, failure cases, side effects, and verification conditions.

## Checks available now

From the repository root, run `git diff --check` for unstaged tracked changes and `git diff --cached --check` for staged changes. Review whitespace in new untracked files directly. Check relative links and heading targets, and review examples and technical claims using the [writing guide](writing.md#review-checklist). Report each check with its observed result and any limits.

## Tooling planned for bootstrap

Go module setup, test and build commands, lint, CI, and a documentation lint command are future bootstrap work. droidctl pins textlint and its rules in the documentation toolchain and exposes them through `make docs-lint`. Evaluate a similar target for vee during bootstrap once the maintenance cost and rule set are understood. See [droidctl's writing guide](https://github.com/gkzz/droidctl/blob/c1fe4886de6bda045688a26264fdeb75eb3fbb1c/docs/writing.md).

The next product-development task is the [scanner adoption spike](specs/evidence.md#scanner-adoption-gate). Keep its real-provider runs separate from routine checks.
