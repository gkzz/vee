# ADR 0014. Separate dependency comparison from report consumers

Status — **Accepted**, 2026-12-20. See [Discussion #123](https://github.com/gkzz/vee/discussions/123#discussioncomment-20549258).

## Context

[ADR 0012](0012-shared-report.md) introduced a shared report for text and JSON. A reviewer should be able to display the same result later, even without the original Git checkout. A second comparison could observe different inputs.

## Decision

Keep one Go module and one vee binary. The comparison core owns declaration matching, classification, completeness, diagnostics and report construction. The core stays independent of presentation features and GitHub. The CLI coordinates execution and maps outcomes to exit codes without changing the result.

The core and presentation features depend on the shared report. The report defines the data model, JSON v1 codec, validation and default text representation. It has no dependency on the core, CLI, optional features or GitHub.

Consumers use a saved report as their sole source of comparison data. They require no Git checkout. They never read Git snapshots or invoke the comparison core. Only the GitHub integration appends to the job summary. A future Action delegates comparison and presentation to the CLI.

## Consequences

The shared report defines validity. The core determines completeness. The renderer or integration reports whether rendering and delivery succeeded.

A valid incomplete report must remain renderable with confirmed changes, diagnostics and a visible incomplete status. For example, a summary can show confirmed npm changes alongside a mise diagnostic and mark the comparison as incomplete. The workflow or Action must preserve a comparison failure even when rendering succeeds.

This preserves local comparison under [ADR 0010](0010-deterministic-dependency-diffs.md). It adds no online discovery. The first planned consumer is `vee show`, followed by `vee github summary`. [ADR 0015](0015-go-package-layout.md) records the package layout decision. Extension mechanisms and individual command contracts remain open.
