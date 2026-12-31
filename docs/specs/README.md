# vee specifications

These specifications describe the local dependency comparison contract. For the decision to focus on deterministic dependency diffs, see [ADR 0010](../development/adr/0010-deterministic-dependency-diffs.md). Details such as command syntax, JSON fields and diagnostics remain in the specifications.

## Comparison contracts

| Behavior | Specification |
| --- | --- |
| Command arguments, help, output and exit codes | [CLI conventions](cli.md) |
| Configuration responsibilities, opt-in settings and precedence | [Project settings](project-settings.md) |
| Group requested and locked mise versions | [Mise lock comparison](mise-lock.md) |
| Compare tools in mise tasks and record the current JSON v5 scope | [Mise task tools](mise-task-tools.md) |
| Display a saved JSON report | [Show](show.md) |
| Git snapshot capture, revalidation and manifest correspondence | [Git snapshot](git-snapshot.md) |
| Go, npm and mise declaration matching, text and JSON v1 reports, diagnostics and exit status | [Shared diff contract](staged-diff.md), [package.json](package-json.md) and [mise](mise.md) |
| Staged dependency comparison | [Shared diff contract](staged-diff.md) |
| Comparison between committed revisions | [Revision diff](revision-diff.md) |

The implementation entry points are [CLI](../../internal/cli), [Git snapshot handling](../../internal/staged) and [dependency comparison](../../internal/diff). Tests live beside the Go implementation.

## Approved checks awaiting implementation

- [GitHub Actions step references](workflow-actions.md)
- [Dockerfile base images](dockerfile.md)
- [Version extraction and comparison with custom managers](custom-managers.md) ([local validation](project-settings.md#check-a-proposed-settings-file) is available)
- [JSON v6 as the sole format after migration](report-scope-v6.md) and [replay rules](show.md#json-v6-replay)

## Research experiments

[Experimental pnpm review](../experimental/pnpm.md) explains how the Action works and summarizes its limits. [Selected pnpm roots](pnpm-roots.md) defines the Action and local summary contract.

## Specification lifecycle

Discuss proposals and acceptance criteria in [GitHub Discussions](https://github.com/gkzz/vee/discussions). Move agreed specifications to this directory with **Approved** status and a link to the originating Discussion. Keep proposed ADRs in Discussions. Record accepted decisions in `docs/development/adr/`. Follow the [TDD workflow](../development/tdd.md) when behavior changes.

The approved mise comparison scope is recorded in [ADR 0013](../development/adr/0013-mise.md).
