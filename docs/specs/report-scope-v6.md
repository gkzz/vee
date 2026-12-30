# Effective comparison scope and JSON v6

**Approved** in [Discussion #311](https://github.com/gkzz/vee/discussions/311#discussioncomment-20835513), amended by [Discussion #346](https://github.com/gkzz/vee/discussions/346#discussioncomment-20893049). Only the commitment to ongoing v1–v5 replay changes. [ADR 0024](../development/adr/0024-json-v6.md) records the decision.

The [current formats](staged-diff.md#json-output) remain in effect. [Issue #317](https://github.com/gkzz/vee/issues/317) tracks the detailed contract, implementation and verification. After the release boundary, vee reads and writes only JSON v6.

## Effective scope

Users select checks. The writer selects the report format. Keep schema versions out of [project settings](project-settings.md). Preserve explicit `--config`, precedence and baseline selection. Adding `--json` changes only the representation.

Record the same scope when flags and settings select the same checks. Record the selection even when no files match or no changes appear.

- Record whether [workflow steps](workflow-actions.md), [Dockerfile images](dockerfile.md), [mise task tools](mise-task-tools.md) and [mise minimum versions](mise.md#minimum-required-mise-version) were enabled.
- Preserve the [mise lock mode and selected directories](mise-lock.md#explicit-directories), including directories without updates.
- Distinguish disabled checks, enabled checks with zero detected changes and incomplete coverage. An empty result cannot establish that a matching file existed.

## Changes and replay

Preserve the workflow path, job ID, action path and literal refs. For each Dockerfile stage, preserve the file, stage identity and each side’s registry, port, repository, tag and digest. Keep absent components absent. Count a combined tag and digest edit once.

Include grouped lock updates in totals and empty-result checks. Keep confirmed changes and diagnostics when coverage is incomplete. Identify the affected check and file without copying script contents or build argument values.

Identify checks by `manager` and `kind` in [scope](show.md#required-fields). Include each of the eight initial checks once, even when disabled. Omit later checks when disabled. Always record enabled checks, including empty and incomplete comparisons. Omission of a later check tells the reader nothing about writer support.

Check the entire report before output. Reject unknown checks even when disabled, empty or mixed with known results. Reject missing required fields, unknown scope keys, unsupported change types and results that contradict scope or [diagnostic exclusions](show.md#diagnostic-exclusions). Keep independent changes.

[Offline replay](show.md#json-v6-replay) requires no Git access, project settings or original command. After migration, reject v1–v5 and unknown versions with empty stdout, an explicit error on stderr and exit 1. Offer no conversion command.

Only context that cannot affect interpretation may be ignored. [Issue #316](https://github.com/gkzz/vee/issues/316) tracks separate discussions about optional metadata, configuration discovery and settings previews.

## Migration checks

1. Agree on the [wire format](show.md#json-v6-replay) and fixtures. Build the reader first, then the writer. Keep public behavior and writer defaults unchanged during preparation.
2. Test staged and revision reports with each new check alone, both and neither. Include mise combinations and all optional checks off. Check scope, results, stdout, stderr and exit status across CLI text, offline replay, Actions logs and job summaries.
3. Check direct scripts, external users, archived reports, GitHub Actions and mixed-version CI. Record evidence in [#202](https://github.com/gkzz/vee/issues/202). Reconsider the switch if serious problems emerge.
4. Publish a migration guide before release. Identify the one-time breaking change, script updates and how to keep a matching older binary for saved reports.
5. After verification, switch public readers and writers together at an explicit release boundary. Remove legacy readers, writers and compatibility paths. Keep minimal rejection tests for versions 1 through 5 and unknown versions.

## Future checks

Test the oldest supported reader with empty, new-only, mixed and mixed incomplete reports. A new manager alone needs no version bump if that reader displays results faithfully or explicitly rejects the report before output. Introduce a new version for breaking changes to field meanings, completeness or counting rules, or any risk of silent misinterpretation. Decide long-term compatibility guarantees separately.
