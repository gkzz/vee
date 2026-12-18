# vee specifications

These specifications describe the local dependency comparison contract. The proposal to focus vee on deterministic dependency diffs is [ADR 0010](https://github.com/gkzz/vee/discussions/107) (**Proposed**). Details such as command syntax, JSON fields and diagnostics remain in the specifications.

## Comparison contracts

| Behavior | Specification |
| --- | --- |
| Git snapshot capture, revalidation and manifest correspondence | [Git snapshot](git-snapshot.md) |
| Staged Go requirement comparison and JSON schema version 1 | [Staged diff](staged-diff.md) |
| Comparison between committed revisions | [Revision diff](revision-diff.md) |

The implementation entry points are [CLI](../../internal/cli), [Git snapshot handling](../../internal/staged) and [dependency comparison](../../internal/diff). Tests live beside the Go implementation.

## Specification lifecycle

Discuss proposals and acceptance criteria in [GitHub Discussions](https://github.com/gkzz/vee/discussions). Move agreed specifications to this directory with **Approved** status and a link to the originating Discussion. Keep proposed ADRs in Discussions. Record accepted decisions in `docs/adr/`. Follow the [TDD workflow](../tdd.md) when behavior changes.
