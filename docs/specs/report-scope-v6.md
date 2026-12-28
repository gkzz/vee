# Effective comparison scope and JSON v6

**Approved** in [Discussion #311](https://github.com/gkzz/vee/discussions/311#discussioncomment-20835513). [Issue #317](https://github.com/gkzz/vee/issues/317) tracks the field definitions, reader implementation and migration checks. The [current report formats](staged-diff.md#json-output) remain in effect.

## Effective scope

Users select checks. The writer selects the report format. Keep schema versions out of [project settings](project-settings.md). Preserve explicit `--config`, precedence and baseline selection. Adding `--json` changes only the representation.

Target v6 for all new reports after the [migration checks](#migration-checks). Record the same scope when flags and settings select the same checks. Record the selection even when no files match or no changes appear.

- Record whether [workflow steps](workflow-actions.md), [Dockerfile images](dockerfile.md), [mise task tools](mise-task-tools.md) and [mise minimum versions](mise.md#minimum-required-mise-version) were enabled.
- Preserve the [mise lock mode and selected directories](mise-lock.md#explicit-directories), including directories without updates.
- Distinguish disabled checks, enabled checks with zero detected changes and incomplete coverage. An empty result cannot establish that a matching file existed.

## Changes and replay

Preserve the workflow path, job ID, action path and literal refs. For each Dockerfile stage, preserve the file, stage identity and each side’s registry, port, repository, tag and digest. Keep absent components absent. Count a combined tag and digest edit once.

Include grouped lock updates in totals and empty-result checks. Keep confirmed changes and diagnostics when coverage is incomplete. Identify the affected check and file without copying script contents or build argument values.

For v6, determine which checks ran from their explicit scope values. Never infer that a check ran from the presence of `scope` or one of its fields.

Keep [offline replay](show.md) of v1–v5 under existing rules. Leave scope unknown when a historical format cannot establish it. For example, an empty v1 report cannot tell a reader whether the `--mise-min-version` check ran.

Readers must check the entire report before rendering. Reject unsupported versions, managers and change types. For v6, reject missing required scope fields, unknown scope keys even when false, and contradictions between scope and results. Replay must require no Git access, project settings or original command.

Only context that cannot affect interpretation may be ignored. [Issue #316](https://github.com/gkzz/vee/issues/316) tracks separate discussions about optional metadata, configuration discovery and settings previews.

## Migration checks

1. Before implementing the reader, define the v6 payload, validation and rendering rules in the [offline replay specification](show.md). Add reader support before changing the writer. Keep v1–v5 fixtures.
2. Test staged and revision comparisons with each new check alone, both and neither. Include mise combinations and record exit status, stdout and stderr across reader versions.
3. Verify that CLI text, offline replay with `vee show`, GitHub Actions logs and job summaries agree on scope and results. Include a v6 report with all optional checks disabled.
4. Assess direct JSON consumers, scripts and mixed-version CI. Record [dogfooding evidence](https://github.com/gkzz/vee/issues/202) and document breaking changes and migration examples.
5. Keep current writer defaults until the review establishes acceptable migration costs. Switch only at an explicit release boundary. Revisit rollout if the evidence is insufficient.

For each future capability, test the oldest supported reader with empty results, only the new change type, mixed changes and mixed incomplete results. Require faithful interpretation or explicit rejection before output. Introduce a new version if readers could silently lose coverage, omit changes or miscount updates.
