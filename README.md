# vee

**Know before you upgrade.**

vee (Version Evidence Explorer) is a proposed local-first CLI for reviewing dependency changes. It brings together what changed, what could affect your project, and what to verify before committing.

The first workflow will compare Go module declarations in HEAD and the Git index. The report will show version changes, known advisory transitions, upstream release notes, declared Go requirements, and gaps in evidence.

```sh
# Planned interface
vee review --staged
vee review --staged --format json
```

A basic review will use local Git data and pre-positioned evidence, without a GitHub token or Renovate. Vulnerability checks will run the pinned official OSV-Scanner image in Docker with a pre-positioned local database. The optional network flag applies only to release notes for user-approved public upstreams.

A pre-commit hook can use the CLI exit status to stop on an introduced advisory or an incomplete planned vulnerability check. The report will still show completed observations and explain gaps.

## Design review

This repository is in the design phase. See the [MVP contract](docs/specs/mvp.md), [architecture](docs/architecture.md), [threat model](docs/threat-model.md), and [implementation plan](docs/roadmap.md). Tool findings and upstream design history are recorded in the [research notes](docs/existing-tools.md) and [renodash migration notes](docs/migration.md).
