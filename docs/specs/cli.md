# CLI proposal

```sh
vee review --staged
vee review --staged --format json
vee review --staged --allow-network
```

Require `--staged` for this command. Default to text, no network, and a bounded review. Accept trusted local evidence and DB paths and release mappings via explicit invocation or user-owned settings. Derive review scope from the captured Git changes. Repository-owned settings cannot exclude dependencies or expand permissions in the MVP.

Text and JSON share one normalized report. JSON includes a schema version and deterministic ordering. It records review scope, required checks and planned and completed work. Include exclusions or skips with their reasons. Record per-side observations with coverage and provenance. Report the policy result separately with every applicable stop reason. Diagnostics go to stderr. A provider deadline yields a partial report if core inputs remain valid.

## Default policy and exit status

After comparison, evaluate the fixed policy over the [required checks](evidence.md#required-checks-and-provider-planning) and advisory transitions. The report includes the allow or block decision and its reasons with references to the underlying evidence. Revalidate the [snapshot](git-snapshot.md#snapshot-revalidation) before finalizing the decision and rendering the report. Map the final result to the CLI status after rendering.

| Proposed status | Meaning |
| --- | --- |
| `0` | Policy allowed the review within its stated scope |
| `1` | Fatal capture, manifest parse, scope determination, snapshot change or revalidation failure, or output failure |
| `2` | Invalid arguments |
| `3` | A required vulnerability observation or comparison is incomplete, failed, or Unknown |
| `4` | At least one confirmed Introduced advisory |
| `130` | Handled user interrupt |

Fatal failures and user interrupts have their own statuses. When both policy stop reasons apply, return `3` and retain both reasons and all confirmed findings in the report. A failure to capture or parse core inputs, or to determine a bounded review scope, returns `1`. Emit trustworthy partial results when possible. An unresolved target within an identified scope returns `3`.

With complete required checks, Resolved and Persisting advisories allow the commit and remain visible. Report gaps in supporting evidence and documented scope limits. This includes missing release notes and unchecked API compatibility. A higher minimum Go version is also reported. These findings alone do not block a commit. Exit `0` provides no safety guarantee.

An empty execution plan requires neither Docker nor a DB. An empty plan can still block if requirements are unresolved or unsupported. A trustworthy review with no relevant vulnerability changes passes without starting Docker after revalidation.

## Pre-commit integration

Call `vee review --staged` once as an independent step in the user-owned hook and propagate its exit status. A hook may stop on an earlier check's failure. A successful Secretlint skip must return only from the Secretlint step so vee still runs. The reference hook filters staged changes with `--diff-filter=ACMRT`, which excludes deletions. Do not reuse this filter for vee. vee determines its own scope, including deletion-only changes to `go.mod` or `go.work`. The CLI has no hook installation side effects. See the [reference hook](https://github.com/gkzz/dotfiles/blob/main/git/hooks/pre-commit).

## Recovery guidance

Include stable stop reasons and an actionable message in terminal and JSON output when a report can be emitted. Retain every applicable reason and its evidence links. Link to local preparation documentation where applicable.

| Stop reason | Guidance |
| --- | --- |
| `database_missing` | Prepare and select a verified offline DB revision using the [manual preparation guidance](network-policy.md#manual-scanner-preparation). |
| `image_missing` | Acquire and verify the pinned image on the trusted daemon outside the review. See [manual preparation](network-policy.md#manual-scanner-preparation). |
| `docker_unavailable` | Start the supported local runtime and verify the trusted endpoint and permissions. See the [Docker boundary](network-policy.md#local-docker-boundary). |
| `scan_timeout` | Check local runtime health and resource constraints, then rerun the review. |
| `unsupported_target` | Identify the affected declaration and side, and describe the unsupported coordinate or mapping and any supported way to resolve it. |
| `advisory_introduced` | Show the advisory ID, affected module and version, and the advisory URL when available. |
| `snapshot_changed_during_review` | Explain that HEAD or staged dependency inputs changed. Rerun `vee review --staged`. |
| `snapshot_revalidation_failed` | Explain the read or consistency error, then rerun after resolving it. |

## Illustrative output

```text
HEAD → Git index   Network disabled
go.mod · example.org/library  v1.2.0 → v1.5.0
  Advisory EXAMPLE-1 resolved (declared module scope)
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
