# ADR 0015. Keep a flat Go package layout for comparison and reporting

Status — **Accepted**, 2026-12-20. See [Discussion #126](https://github.com/gkzz/vee/discussions/126).

## Context

[ADR 0014](0014-report-consumers.md) separates comparison from presentation. At the time of this decision, the [CLI](https://github.com/gkzz/vee/tree/32ad91b8074e8e14126778f821d74c7d2d4fd10b/internal/cli) also classifies version changes, builds reports and formats output. Saved report consumers need the report model and rendering code without Git access.

## Decision

Keep one Go module and one binary. Add two packages beside the existing three under `internal/`. The table describes the target layout. See [architecture](../architecture.md) for the current implementation.

| Package | Responsibility |
| --- | --- |
| `cli` | Parse arguments, coordinate calls, write output and set exit codes. |
| `staged` | Read Git snapshots for both diff modes and recheck the staged snapshot before output. |
| `diff` | Match manifests and declarations. Return confirmed changes and comparison issues in `diff.Result`. |
| `compare` | Classify changes, determine completeness and build a `report.Report` from `diff.Result` with `compare.Build`. |
| `report` | Define the shared model, JSON v1 codec, validation and default text output. |

Keep Git access in `staged`. Document the distinction between `diff` and `compare` in their package comments. Both can work on data in memory.

Use separate files within a package when code shares a model and dependencies. Split packages when callers need different dependencies. Defer a rule for plural directory names. Start with `internal/github/summary.go` when the summary command needs a writer. Revisit the layout if GitHub takes on another role.

## Alternatives

Grouping packages under `core/` would make comparison code easier to find. Grouping by feature would put Git capture and comparison together. Both require moving existing packages and their tests. Neither grouping enforces import boundaries.

Putting the builder in `diff/report.go` would save a package but make declaration comparison depend on the report model.

## Consequences

The flat layout preserves import paths but gives readers fewer clues about package roles. Mirror the package paths in the [package specifications](../../specs/internal/README.md).

Check direct and transitive imports in CI. Fail the check if `report` depends on the CLI, comparison code, optional features or GitHub. Preserve text, JSON v1, diagnostics, exit codes and snapshot checks in both diff modes.
