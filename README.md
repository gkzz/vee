# vee

**Know before you upgrade.**

vee (Version Evidence Explorer) reviews staged Go dependency changes before you commit. It shows what changed, which advisories appeared, and what you still need to check.

## Use

From the vee repository, install the CLI with Go 1.26 or later. This example installs it in a temporary directory for the current shell.

```sh
bin="$(mktemp -d)" &&
  GOBIN="$bin" go install ./cmd/vee &&
  export PATH="$bin:$PATH" &&
  vee diff --help
```

For a persistent installation, run `go install ./cmd/vee` with your usual Go binary directory on `PATH`. To build a standalone binary, run `go build -o /tmp/vee ./cmd/vee`.

### Compare staged changes

Run `vee diff --staged` in your Git repository to see which Go requirements changed between HEAD and the index. This [local comparison](docs/specs/staged-diff.md) needs no network access. It skips unstaged edits and makes no policy decision.

A downgrade still returns exit status 0. If the comparison is incomplete, vee marks the output, explains the gaps on stderr and returns 1.

### Read a staged diff as JSON

Run `vee diff --staged --format json` for a [JSON report](docs/specs/staged-diff.md#json-output). Check `complete` before counting `changes`. An empty array with `complete: true` means no requirements changed.

An incomplete comparison returns 1 and keeps confirmed changes. Check `diagnostics` for the affected paths and codes. If vee cannot produce a report, it returns 1 and explains the failure on stderr. Retry if the snapshot changed.

### Compare committed changes

Run `vee diff main...HEAD` to see which Go requirements changed on your branch since it diverged from main. The [revision comparison](docs/specs/revision-diff.md) ignores staged and unstaged edits. It uses local Git history and never fetches updates.

Use `vee diff origin/main...HEAD --format json` for the same JSON format as a staged diff. Both endpoints can be HEAD, a branch, a remote-tracking branch or a full commit ID. If a shallow clone lacks a unique merge base, deepen the clone and retry.

In a [trial on a real update](docs/research/dependency-workflow.md#installed-cli-trial), the report showed six indirect downgrades alongside 15 upgrades. Check each downgrade before deciding whether to accept the update.

### Review with OSV

**Before you query OSV**, export `GOPRIVATE` in your shell if you use private modules. vee reads it from the process environment and ignores settings saved only with `go env -w`. Only approve [public module versions](docs/specs/online-osv.md#plan-and-authorize) you agree to send to OSV.

Run the review from the Git repository with your staged `go.mod` change. For example, if you staged an upgrade of `golang.org/x/mod` from `v0.42.0` to `v0.43.0`, approve both versions for this invocation.

```sh
vee review --staged --allow-osv \
  --allow-osv-target golang.org/x/mod@v0.42.0 \
  --allow-osv-target golang.org/x/mod@v0.43.0
```

The [supported workflow](docs/adr/0007-online-review-flow.md) uses online OSV lookups. Without `--allow-osv`, the CLI uses the [local evidence workflow](docs/specs/offline-vuln.md), which remains available outside the supported scope.

- If an online review blocks, read **Blocking reasons and next steps** for [recovery guidance](docs/specs/cli.md#recovery-guidance).
- Even after approval, look for [**Suggested checks**](docs/specs/cli.md#review-checklist). This section appears only when vee has follow-up questions.
- For automation, see the [exit status rules](docs/specs/cli.md#default-policy-and-exit-status) and [pre-commit example](docs/testing.md#pre-commit-verification).

## Scope and status

`vee diff` compares staged or committed Go requirements. `vee review --staged` checks staged changes against HEAD. Unsupported contexts such as workspace changes can block review. Approval covers only the reviewed declarations. It says nothing about the resolved dependency graph, vulnerable code reachability or build success.

You can supply separate evidence files for [Go requirements](docs/specs/go-requirements.md), [version metadata](docs/specs/version-metadata.md), [retractions](docs/specs/retraction.md) and [GitHub release notes](docs/specs/release-notes.md). These checks are advisory.

See the [architecture](docs/architecture.md) for how review works and the [roadmap](docs/roadmap.md) for verified scenarios and limitations.

## Development setup

Start with the [development guide](docs/development.md#documentation-tooling) and [contribution guide](CONTRIBUTING.md). Run `make help` to list available targets. The [documentation index](docs/README.md) links to specifications, tests and design decisions.
