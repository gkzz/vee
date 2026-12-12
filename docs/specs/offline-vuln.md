# Offline vulnerability review slice

This slice implements the staged declaration workflow with a trusted, local evidence import. The [specification index](README.md) lists the implemented contracts and MVP proposals.

| Area | Decision for this slice |
| --- | --- |
| Input | Compare regular staged `go.mod` declarations with HEAD. Ignore unstaged edits and intent-to-add entries, including symbolic links. Inherited Git pathspec settings do not change which manifests are reviewed. Report changed requirements within each path. Block on workspace changes, ambiguous manifest moves, or changed declarations affected by unsupported workspace, replacement or exclusion contexts. |
| Evidence | Import an explicit file with `vee sync --from FILE [--evidence FILE]`. Both commands default to `vee/evidence.json` under the user configuration directory. Sync creates missing destination directories and installs the file atomically. See [validation](#evidence-format) and [sync recovery](#sync-recovery). |
| Review | Use `vee review --staged [--format json] [--evidence FILE]`. Review reads local Git, vulnerability evidence, and optional [Go requirement](go-requirements.md), [version metadata](version-metadata.md), [retraction evidence](retraction.md), and [release notes evidence](release-notes.md). It never launches a detector or a Go toolchain. |
| Policy | Preserve status 0 for allow, 1 for fatal errors, 2 for arguments, 3 for incomplete required evidence, 4 for newly reported findings, and 130 for interrupt. Status 3 takes precedence over 4. A continued finding alone allows the update. An explicit vulnerability coverage policy may treat only documented missing or stale coverage as non-blocking while preserving UNKNOWN. |
| Freshness | Require both observation time and dataset update time to be at most 30 days old for sync and required lookups. The dataset must predate or coincide with observation, and observation must predate or coincide with review or import. Missing dataset update time or provider version makes the snapshot unusable for required lookups. Sync rejects unusable inputs and preserves the previous file. |
| Alternatives | When a completed comparison reports findings at the target, consider newer stable published versions with the same module path and semantic major. Order by Go semantic version and suggest the first exact observation with no findings. Report suggestions for both continued and newly reported findings. Missing required observations keep the comparison incomplete. Keep the original policy decision. |
| Replacement | For the same source, reject an older observation or an older dataset, even when the exact target set changes. A schema 1 snapshot without a dataset timestamp can be refreshed by a snapshot with an equal or newer observation time. |
| Deferred | Automatic acquisition, project-policy overrides, resolved graphs, and Renovate integration. |

## Vulnerability coverage policy

Evidence evaluation does not depend on the blocking policy. The default `required` mode keeps the existing fail-closed behavior. Explicit `advisory` mode warns about selected vulnerability coverage gaps.

These gaps include an absent default evidence file or missing exact-coordinate observations. Missing or stale provider and dataset freshness data also qualify. Contradictory timestamps do not qualify.

An explicitly selected evidence file that cannot be read or validated remains a blocking error. Contradictory provenance timestamps, ambiguous advisory identity, unsupported targets, ambiguous manifest correspondence, unresolved workspace scope, and fatal snapshot or output errors also remain blocking. Report eligible coverage warnings for independently evaluated changes even when a scope reason blocks the review. Confirmed newly reported findings always block. Other checks keep their current behavior.

Both modes use the same evidence evaluation. Preserve UNKNOWN results, available findings, and incomplete reasons. Review JSON retains schema 1 and adds a `policy` object with `vulnerability_coverage`, `blocking_reasons`, and `warnings`. Each policy reason identifies the reason and includes path and module when available. Existing observation fields, top-level `reasons`, and `decision` keep their meanings. Text reports show the selected policy and any non-blocking coverage warnings.

When an incomplete required comparison and a confirmed new finding coexist, `required` returns status 3 and preserves both. In `advisory`, if every incomplete comparison is eligible for warning treatment, a confirmed new finding returns status 4 and the coverage warnings remain visible. Any remaining incomplete blocker takes precedence and returns status 3. Capture, parse, scope determination, revalidation, output errors, invalid arguments, and cancellation keep their existing statuses.

## Implementation and tests

See the package specifications for [command dispatch](internal/cli/README.md), [staged inputs](internal/staged/README.md), [evidence handling](internal/evidence/README.md), and [review evaluation](internal/review/README.md).

| Area | Source | Regression tests |
| --- | --- | --- |
| Commands, status and output | [CLI dispatch](../../internal/cli/cli.go), [review workflow](../../internal/review/review.go), [report rendering](../../internal/review/report.go) | [CLI integration](../../internal/cli/cli_test.go) |
| Staged manifests and final snapshot check | [Change extraction and revalidation](../../internal/staged/changes.go), [Git commands and snapshot capture](../../internal/staged/git.go) | [Index selection and revalidation](../../internal/cli/git_test.go), [manifest scope](../../internal/cli/cli_test.go) |
| Evidence validation, freshness and import | [Snapshot reader](../../internal/evidence/evidence.go), [atomic installation](../../internal/evidence/install.go) | [Invalid inputs, freshness, locking and cancellation](../../internal/cli/cli_test.go) |
| Advisory comparison and alternatives | [Vulnerability evaluation](../../internal/review/vulnerabilities.go) | [Alias comparison](../../internal/review/vulnerabilities_test.go), [coverage policy decisions](../../internal/cli/review_policy_test.go), [decisions and suggestions](../../internal/cli/cli_test.go) |

## Review failures

If the initial read of a staged manifest fails, review writes a diagnostic to standard error, leaves standard output empty, and exits with status 1. See the [invalid manifest regression](../../internal/cli/manifest_diagnostics_test.go).

## Git index selection

Resolve a relative `GIT_INDEX_FILE` from the worktree root, even when the command runs from a subdirectory. Use an absolute `GIT_INDEX_FILE` as supplied. Git selects its usual index when no alternate file is set. Review fixes the alternate index path at startup and uses it for both the initial snapshot and the final check.

## Sync recovery

Sync serializes imports targeting the same file. Sync preserves an unreadable or malformed destination. Move it aside before retrying. Sync creates a sibling `.lock` file while comparing and replacing the destination. A concurrent sync fails and can be retried. If a sync process is forcibly terminated, remove the leftover lock once no sync is running.

After validating the arguments, sync checks for cancellation before reading the source and immediately before renaming the prepared file. If either check observes cancellation, sync returns 130, preserves the previous evidence and removes any temporary file and lock it created. A successful rename commits the installation and returns 0.

## Evidence format

Reject duplicate JSON object keys, including case variants. A schema 1 JSON file has `source`, `provider_version`, an immutable upstream revision identifier in `dataset`, `dataset_updated_at`, `generated_at` and a `targets` array. Both timestamps use RFC 3339. Schema 1 files created before the provenance fields were added still decode. Required lookups report `dataset_freshness_unknown` when the dataset update time is missing or null and `provider_version_unknown` when only the provider version is missing. Each target names a `module` and `version`, an optional `published` flag and an explicit `findings` array. An empty array asserts that the external producer completed a lookup for the exact Go module and version. Each finding has an `id`, optional `aliases` and optional `url`. The producer must exclude withdrawn records and restrict findings to the exact coordinate. A missing target leaves coverage unknown. The snapshot identity in review is the SHA-256 of the imported bytes.

Select files from a trusted producer outside the reviewed change and use trusted parent directories. Review treats an evidence file that is a symbolic link as unavailable. Sync rejects symbolic links at the source or destination, including dangling links, and preserves the destination. A structural check cannot prove that a producer evaluated a coordinate or correctly represented an upstream record. Existing detector investigations remain the adoption criteria for a bundled producer.

## Advisory identity

Compare IDs and aliases through connected components across both observations. Repeated identifiers and shared or transitive aliases can represent the same advisory. A component is ambiguous if it contains distinct identifiers from the same recognized namespace. Recognized namespaces use the case-sensitive prefixes `CVE-`, `GHSA-` and `GO-`. Check both primary IDs and aliases. Provider-specific identifiers can link records and carry no namespace uniqueness check.

Check findings in every available observation for the comparison, including when one required observation is missing. An ambiguous component makes the comparison UNKNOWN with reason `advisory_identity_conflict` and exit status 3 in both coverage modes. Keep the raw findings visible. If an observation is also missing, report `observation_missing` as the evidence reason. Compute introduced and resolved findings only when coverage is complete and identity is unambiguous. The producer must supply aliases that refer to the same advisory.

## Acceptance

Use temporary Git repositories and exact-target fixture snapshots. Exercise clean and newly affected staged versions, an aliased continued finding, and a candidate affected by a different advisory. Verify missing, stale, and unsupported inputs, suggestions for both continued and new findings, and preservation of the previous bytes after invalid or older imports. Exercise the shared default path, a legacy snapshot refresh, and a busy sync destination. Recheck HEAD and the relevant index inventory before returning a decision.

Verify that a `go.work` symbolic link added with `git add -N` leaves the review and index identity unchanged. Fully staging the link should block as a workspace change. Verify that review reports unavailable evidence for a symbolic link and that sync rejects linked sources and destinations without changing the links or their targets.

Verify that shared and transitive aliases produce the same comparison when findings are reordered. Reversing the observations should exchange the introduced and resolved advisory sets. Verify that conflicting identifiers produce exit status 3 in both coverage modes and include the raw findings, including when the before or after observation is missing. Cancel sync before reading the source and before the rename, and verify that the previous evidence is unchanged and no lock or temporary file remains.

Compare the default index with a distinct alternate index. Run review from the root and a subdirectory with the same relative alternate path and compare the results with an absolute path. Change the selected index during review and verify that the final check reports the change and blocks.

## Design review against the handoff

| Area | Existing design | Decision for the implemented slice |
| --- | --- | --- |
| CLI and status | Staged review with detailed status codes and optional release lookups | Defer release lookups. |
| Detection | Delegate matching to one validated detector. Investigations found completed exact-target coverage unproven for the tested profiles. | Consume explicitly completed per-coordinate observations from a trusted local producer. Automatic acquisition and provider integration still require verification. |
| Policy | Newly reported findings block. Still reported findings and supporting gaps are visible. Proposed DB age was informational. | Apply the freshness rules above. Defer the proposed seven-day release-age rule. |
| Alternative selection | No implemented candidate evaluation | Use the same dataset for the alternative selection described above. |
| Scope | Broad staged Go manifests, workspace semantics, supporting release data and Go requirements | Support changed dependency declarations and a separate [Go version check](go-requirements.md). Defer workspace resolution and release notes. |

The initial checkout contained design documents and an OSV archive feasibility fixture. It had no Go CLI or Go test suite. That fixture covers upstream archive cases. The review tests use a fixture at the completed observation boundary because it exercises policy independently of detector semantics.

## Illustrative evidence

This synthetic example records two completed lookups. Set the observation time and identifiers from the producer when preparing an actual file.

```json
{
  "schema": 1,
  "source": "fixture",
  "provider_version": "v1.0.0",
  "dataset": "example-revision",
  "dataset_updated_at": "2026-12-07T00:00:00Z",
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
