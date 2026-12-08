# vee

**Know before you upgrade.**

vee (Version Evidence Explorer) is a proposed local-first CLI for reviewing dependency changes. It brings together what changed, what could affect your project, and what to verify before committing.

The primary MVP workflow is a pre-commit review that will compare Go module declarations in HEAD and the Git index. The report will show version changes and known advisory transitions. It will also include upstream release notes, declared Go requirements and gaps in evidence.

```sh
# Planned interface
vee review --staged
vee review --staged --format json
```

A basic review will use local Git data and pre-positioned evidence, without a GitHub token or Renovate. The proposed provider uses a pinned official OSV-Scanner image in local Docker with a pre-positioned database. Adoption depends on validating its per-target evidence contract. The optional network flag applies only to release notes for user-approved public upstreams.

The [default policy](docs/specs/cli.md#default-policy-and-exit-status) blocks on a confirmed introduced advisory. It also blocks when a required vulnerability check or comparison is incomplete. Supporting evidence gaps appear in the report without blocking on their own. The report retains usable evidence when a check fails. A successful exit requires an allow decision and revalidation of HEAD and the relevant index entries.

## Design review

This repository is in the design phase. See the [MVP contract](docs/specs/mvp.md), [architecture](docs/architecture.md), [threat model](docs/threat-model.md), and [implementation plan](docs/roadmap.md). Tool findings and upstream design history are recorded in the [research notes](docs/existing-tools.md) and [renodash migration notes](docs/migration.md).

Contributor workflows and design references are listed in the [documentation index](docs/README.md).

## Development setup

See the [development guide](docs/development.md#documentation-tooling) to set up and run documentation checks. Run `make help` to list the available targets.
