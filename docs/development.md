# Development workflow

Start with [AGENTS.md](../AGENTS.md) and the [specification index](specs/README.md). Use the [TDD workflow](tdd.md) for behavior changes and the [writing guide](writing.md) for documentation. Place acceptance criteria beside the authoritative contract. State the contract's scope, inputs and observable outputs. Describe failure cases, side effects and verification conditions.

## Checks available now

From the repository root, run `git diff --check` for unstaged tracked changes. Run `git diff --cached --check` for staged changes. Review whitespace in new untracked files directly. Check relative links and heading targets, and review examples and technical claims using the [writing guide](writing.md#review-checklist). Report each check with its observed result and any limits.

## Tooling planned for bootstrap

Bootstrap work will establish the Go module and its test and build commands. It will also add lint, CI and a documentation lint command. droidctl pins textlint and its rules in the documentation toolchain and exposes them through `make docs-lint`. Evaluate a similar target for vee during bootstrap once the maintenance cost and rule set are understood. See [droidctl's writing guide](https://github.com/gkzz/droidctl/blob/c1fe4886de6bda045688a26264fdeb75eb3fbb1c/docs/writing.md).

See the [implementation plan](roadmap.md) for development priorities. Keep real-provider verification separate from routine checks.
