# ADR 0012. Share a dependency report across text and JSON

Status — **Accepted**, 2026-12-20. See [Discussion #120](https://github.com/gkzz/vee/discussions/120).

## Context

A package can move from development to production and drop to an older version in the same edit. A separate removal and addition hide the downgrade from version filters. Go requirements can also change type without changing version.

## Decision

Match declarations of the same type first. Pair a remaining type transition only when the correspondence is unique and the manager permits it. Record both declarations. Classify the operation and version direction separately.

Build one in-memory report. Render text directly for quick terminal reviews and encode JSON on request for scripts. Both views share the same ordering, diagnostics and completeness. The output destination never selects the format.

## Alternatives and consequences

JSON alone makes small local edits harder to scan. Separate comparisons for each format could disagree on counts or ordering. A shared report lets reviewers see the same downgrade in either format.

This decision changes the npm section matching rule from [Discussion #117](https://github.com/gkzz/vee/discussions/117). It preserves the file scope and ordering rules for versions in [ADR 0011](0011-package-json.md).

We accept a one-time breaking change to the public pre-release v1 shape without a compatibility mode. Scripts must check the new key names, migrate filters and request JSON explicitly. See the [report contract](../../specs/staged-diff.md#json-output).
