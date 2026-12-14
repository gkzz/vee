# CLI proposal

Current commands and output are documented in the [offline vulnerability slice](offline-vuln.md), [Go requirements contract](go-requirements.md), [version metadata contract](version-metadata.md), [retraction evidence contract](retraction.md), and [release notes contract](release-notes.md). See [CLI dispatch](../../internal/cli/cli.go) and [report rendering](../../internal/review/report.go) for the implementation.

The [online review contract](online-osv.md) defines the OSV invocation and authorization rules.

```sh
vee review --staged
vee review --staged --format json
vee review --staged --allow-osv --allow-osv-target golang.org/x/mod@v0.43.0
```

Require `--staged` for this command. Default to text and a bounded local review. Network access requires explicit OSV approval and exact public module targets. Accept trusted local evidence and DB paths and release mappings via explicit invocation or user-owned settings. Derive review scope from the captured Git changes. Repository-owned settings cannot exclude dependencies or expand permissions in the MVP.

Text and JSON share one normalized report. JSON includes a schema version and deterministic ordering. It records review scope, required checks and planned and completed work. Include exclusions or skips with their reasons. Record per-side observations with coverage and provenance. Report the policy result separately with every applicable stop reason. Diagnostics go to stderr. A provider deadline yields a partial report if core inputs remain valid.

## Default policy and exit status

After comparison, apply the fixed policy over the [required checks](evidence.md#required-checks-and-provider-planning) and advisory transitions. The report includes the allow or block decision and its reasons with references to the underlying evidence. Revalidate the [snapshot](git-snapshot.md#snapshot-revalidation) before finalizing the decision and rendering the report. Map the final result to the CLI status after rendering.

| Proposed status | Meaning |
| --- | --- |
| `0` | Policy allowed the review within its stated scope |
| `1` | Fatal capture, manifest parse, scope determination, snapshot change or revalidation failure, or output failure |
| `2` | Invalid arguments |
| `3` | A required vulnerability observation or comparison is incomplete, failed, or Unknown |
| `4` | At least one newly reported finding in a required comparison |
| `130` | Handled user interrupt |

When statuses `3` and `4` both apply, return `3` and keep both reasons and all confirmed findings. Return `1` if vee cannot capture or parse core inputs or determine a bounded review scope. An unresolved target within an identified scope returns `3`. Emit trustworthy partial results when possible.

With complete required checks, findings that are no longer reported or still reported allow the commit and remain visible. Report gaps in supporting evidence and documented scope limits. This includes missing release notes and unchecked API compatibility. A higher required Go version is also reported. These findings alone do not block a commit. Exit `0` provides no safety guarantee.

An empty execution plan requires neither a provider nor a DB. An empty plan can still block if requirements are unresolved or unsupported. A trustworthy review with no relevant vulnerability changes passes without starting a provider after revalidation.

## Pre-commit integration

Call `vee review --staged` once as an independent step in the user-owned hook and propagate its exit status. A hook may stop on an earlier check's failure. A successful Secretlint skip must return only from the Secretlint step so vee still runs. The reference hook filters staged changes with `--diff-filter=ACMRT`, which excludes deletions. Do not reuse this filter for vee. vee determines its own scope, including deletion-only changes to `go.mod` or `go.work`. The CLI has no hook installation side effects. See the [reference hook](https://github.com/gkzz/dotfiles/blob/main/git/hooks/pre-commit).

Verify the [developer-controlled hook](../testing.md#pre-commit-verification) with real commits in disposable repositories. Check the CLI status and Git outcome separately. Missing approval must block with CLI status 3 and a new advisory with status 4. A blocked attempt preserves HEAD, staged content and unrelated edits. Retry the same staged update with explicit approval. An allowed update and an unrelated commit must succeed. An unrelated commit needs no provider lookup.

## Review checklist

For both offline and online reviews, derive suggestions from the completed checks in declaration order. Show **Suggested checks** before recovery and the final decision. Omit the section and JSON `checklist` when empty. Each item has a zero-based `change_index`, a stable `kind`, a suggested `message` and `fields` naming the evidence within that change. Text identifies the manifest, module, target version and fields alongside the same message.

Emit each kind at most once per declaration in this order.

- `introduced` and `still_reported` each suggest checking applicability of the corresponding group of advisories. Raw findings alone do not establish either comparison.
- `go_requirement` suggests checking toolchain compatibility when the target requires a newer Go version than the baseline or the project directive.
- `retraction` suggests reviewing a current or past retraction. A stale observation requires confirmation.
- `supporting_gaps` groups unknown Go compatibility, unknown retraction status without a prior positive result, missing version age and incomplete release coverage (including absent bodies). Skip unsupported and inapplicable checks and removed targets.
  For a missing or invalid project Go directive, point to the staged `go.mod`. When other gaps remain, direct the reader to upstream sources for those gaps only.

Suggestions never request evidence, infer reachability, alter policy or change exit status. Keep them separate from blocking instructions.

## Recovery guidance

Include stable stop reasons and an actionable message in terminal and JSON output when a report can be emitted. Keep every applicable reason and its evidence links. Link to local preparation documentation where applicable.

Approved reviews include an empty JSON array in `blocking_reasons`. Blocked reviews include this array only when it contains at least one structured reason. Treat nil and empty lists alike.

Check the process exit status first. `blocking_reasons` describes policy results. It does not list fatal errors. If snapshot revalidation fails after evaluation, the CLI exits with status 1 and reports `BLOCK`. The report keeps any policy reasons for the original snapshot. The `reasons` array records `snapshot_changed_during_review` or `snapshot_revalidation_failed` with error details. Rerun the review before relying on those results.

The vulnerability policy lists review-wide unsupported scope once when applicable, then one primary reason per blocking change in report order. Only change-specific reasons carry a zero-based `change_index`. Use `unsupported_scope` for unsupported or ambiguous changes and `advisory_newly_reported` for a new advisory. For the same change, `unsupported_scope` takes precedence over a vulnerability coverage gap. For example, an ambiguous manifest match can still report a missing observation in `changes[].evidence_reason`. Online reviews record coverage details in `before_osv` and `after_osv`.

Vulnerability coverage gaps carry `check: "vulnerability"`. Use `evidence_missing` for missing observations, `evidence_stale` for expired observations or datasets and `evidence_incomplete` for other gaps, including unreadable files and incomplete OSV queries. Keep new advisory reasons even when incomplete coverage or unsupported scope takes precedence with status 3.

The **Supporting checks** heading groups individual results without assigning a policy level to the whole group.

Blocked online reviews end with **Blocking reasons and next steps** before the final decision. Each message identifies a snapshot or scope problem, a comparison, or a specific side of a declaration. Supporting checks remain advisory and never generate blocking instructions.

The optional JSON `recovery` array carries the same messages and stable `reason` codes. A zero-based `reason_index` links to `reasons` for scope and snapshot problems. A zero-based `change_index` links to `changes` for declaration problems. When present, `side` identifies `before` or `after`. Report partial failures alongside confirmed new findings. Give coordinate guidance only for sides with a declared version. Preserve coverage and report ambiguous manifest correspondence even when a version is missing. Omit recovery on allowed and offline reviews.

- Distinguish non-regular manifests, unsupported declaration contexts and ambiguous manifest moves. For unsupported contexts, suggest checking `replace`, `exclude` and workspace settings without assuming a specific cause.
- For `target_not_authorized`, show the exact `--allow-osv-target` argument and destination. Ask the developer to confirm that the coordinate is public and approved for disclosure.
- For `private_module`, explain the exclusion without suggesting disclosure or a change to `GOPRIVATE`.
- For incomplete OSV lookups and identity comparisons, explain how to investigate or retry. Preserve partial findings and their coverage.

| Stop reason | Guidance |
| --- | --- |
| `database_missing` | Prepare and select a verified offline DB revision using the [manual preparation guidance](network-policy.md#manual-scanner-preparation). |
| `provider_unavailable` | Prepare the pinned detector and its supported local runtime outside the review. |
| `scan_timeout` | Check local runtime health and resource constraints, then rerun the review. |
| `unsupported_target` | Identify the affected declaration and side, and describe the unsupported coordinate or mapping and any supported way to resolve it. |
| `advisory_newly_reported` | Show the advisory ID, affected module and version, and the advisory URL when available. |
| `snapshot_changed_during_review` | Explain that HEAD or staged dependency inputs changed. Rerun `vee review --staged`. |
| `snapshot_revalidation_failed` | Explain the read or consistency error, then rerun after resolving it. |

## Illustrative output

```text
HEAD → Git index   Network disabled
go.mod · example.org/library  v1.2.0 → v1.5.0
  Advisory EXAMPLE-1 no longer reported (declared module scope)
  Vulnerability coverage  Complete
  Database revision      sha256:…
  Database acquired      2026-06-10 (180 days before review)
  Data updated           Unknown
  Advisories published after this dataset may be missing.
  v1.3.0  Added service-account support
  v1.5.0  Deprecated legacy authentication API
  Release coverage partial (local bundle, v1.4.0 notes unavailable)
  Upstream Go requirement 1.22 → 1.24 (cached endpoint go.mod files)
  API compatibility and runtime behavior  NotChecked

  [ ] Verify Go 1.24 in the environments that build this project
  [ ] Check whether the project uses the deprecated authentication API
  [ ] Review the missing release notes
```
