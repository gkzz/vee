# Offline vulnerability review slice

This slice implements the staged declaration workflow with a trusted, local evidence import. The other specifications describe the broader proposed MVP.

| Area | Decision for this slice |
| --- | --- |
| Input | Compare regular staged `go.mod` declarations with HEAD. Ignore unstaged edits and intent-to-add. Inherited Git pathspec settings do not change which manifests are reviewed. Report changed requirements within each path. Block on workspace changes, ambiguous manifest moves, or changed declarations affected by unsupported workspace, replacement or exclusion contexts. |
| Evidence | Import an explicit file with `vee sync --from FILE --evidence FILE`. Reject duplicate JSON object keys, including case variants, before installing the file atomically. Collection and detector adoption remain separate. |
| Review | Use `vee review --staged [--format json] [--evidence FILE]`. Review reads local Git and a single local evidence file. It never launches a detector or a Go toolchain. |
| Policy | Preserve status 0 for allow, 1 for fatal errors, 2 for arguments, 3 for incomplete required evidence, 4 for newly reported findings, and 130 for interrupt. Status 3 takes precedence over 4. A continued finding alone allows the update. |
| Freshness | Require a snapshot generated within the past 30 days for sync and required lookups. Reject an expired or future-dated import and preserve the existing file. Treat an expired or future-dated file in review as incomplete. Acquisition by sync does not reset this age. The timestamp describes observation time. |
| Alternatives | On a violation, consider newer stable published versions with the same module path and semantic major. Order by Go semantic version and suggest the first exact observation with no findings. This uses the same introduction check plus a clean target requirement for recommendations. Keep the original decision. |
| Deferred | Automatic acquisition, project-policy overrides, retraction and release age, resolved graphs, release notes, and Renovate integration. |

## Evidence format

A schema 1 JSON file has `source`, `dataset`, `generated_at` (RFC 3339) and a `targets` array. Each target names a `module` and `version`, an optional `published` flag and an explicit `findings` array. An empty array asserts that the external producer completed a lookup for the exact Go module and version. Each finding has an `id`, optional `aliases` and optional `url`. The producer must exclude withdrawn records and restrict findings to the exact coordinate. A missing target leaves coverage unknown. Comparing IDs and aliases uses connected components across both observations. The snapshot identity in review is the SHA-256 of the imported bytes.

Select files from a trusted producer outside the reviewed change. A structural check cannot prove that a producer evaluated a coordinate or correctly represented an upstream record. Existing detector investigations remain the adoption criteria for a bundled producer.

## Acceptance

Use temporary Git repositories and exact-target fixture snapshots. Exercise clean and newly affected staged versions, an aliased continued finding, and a candidate affected by a different advisory. Verify missing, stale, and unsupported inputs, no eligible candidate, and preservation of the previous snapshot after invalid sync. Recheck HEAD and the relevant index inventory before returning a decision.

## Design review against the handoff

| Area | Existing design | Decision for the implemented slice |
| --- | --- | --- |
| CLI and status | Staged review with detailed status codes and optional release lookups | Keep the staged interface and statuses. Keep all review operations local. |
| Detection | Delegate matching to one validated detector. Investigations found completed exact-target coverage unproven for the tested profiles. | Consume explicitly completed per-coordinate observations from a trusted local producer. Automatic acquisition and provider integration still require verification. |
| Policy | Newly reported findings block. Still reported findings and supporting gaps are visible. Proposed DB age was informational. | Preserve the introduction policy. Require a snapshot generated within 30 days for required lookups. Leave the proposed seven-day release-age rule out of scope. |
| Alternative selection | No implemented candidate evaluation | Reuse exact observations from the same dataset. Only suggest a published same-major stable version with no reported findings. |
| Scope | Broad staged Go manifests, workspace semantics, supporting release data and Go requirements | Support changed Go requirements first. Defer workspace resolution, release notes, and upstream Go requirements. |

The initial checkout contained design documents and an OSV archive feasibility fixture. It had no Go CLI or Go test suite. That fixture covers upstream archive cases. The review tests use a fixture at the completed observation boundary because it exercises policy independently of detector semantics.

## Illustrative evidence

This synthetic example records two completed lookups. Set the observation time and identifiers from the producer when preparing an actual file.

```json
{
  "schema": 1,
  "source": "fixture",
  "dataset": "example-revision",
  "generated_at": "2026-12-08T00:00:00Z",
  "targets": [
    {
      "module": "example.org/lib",
      "version": "v1.0.0",
      "findings": []
    },
    {
      "module": "example.org/lib",
      "version": "v1.1.0",
      "published": true,
      "findings": [{"id": "EXAMPLE-1"}]
    }
  ]
}
```
