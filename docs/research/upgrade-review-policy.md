# Configurable upgrade review policy

Proposed, 2026-12-14. These notes revise the interview proposals after design review for [Phase 5](../roadmap.md#phase-5--upgrade-review-policy). The [current specifications](../specs/README.md) still govern the CLI. The interview is open. Confirm the scope and issue breakdown before filing GitHub issues.

## GitHub mapping for release age (Q38)

Prefer an exact [Schema 1 release notes mapping](../specs/release-notes.md). Require one for vanity paths such as `golang.org/x/mod`. Without a mapping, infer a repository only for direct `github.com/owner/repo` paths and their submodules. This proposal adds inference for age only. Release notes still require explicit mappings.

Follow [Go module version tags](https://go.dev/ref/mod#vcs-version). Strip a terminal major version suffix such as `/v2` from the module directory. Use an empty tag prefix at the repository root. For `github.com/owner/repo/lib/client/v2` at `v2.1.0`, look for `lib/client/v2.1.0` in `owner/repo`.

Skip GitHub lookups for pseudo-versions. For other versions require explicit module authorization, apply `GOPRIVATE` exclusions and verify public repository identity with [githubrepo](../specs/internal/githubrepo/README.md) before fetching release or tag data. A missing mapping for a vanity path leaves proxy evidence available.

Add a separate acquisition step for release age. Share the mapping reader, authorization checks and GitHub client with release notes. Collect evidence for the exact target of each addition, upgrade or downgrade, including prereleases. Keep release notes interval selection independent. Age review reads prepared evidence offline and never contacts GitHub or the proxy. Separate opt-in OSV requests remain unchanged.

Before adding tag requests, extend the [network policy](../specs/network-policy.md#release-notes-acquisition) for age acquisition. The release notes contract prohibits sending Git references. Specify the allowed endpoints and outbound fields, including whether any tag name may leave the machine. Define request, response size and time limits for the whole acquisition. Keep requests outside that contract disabled. Distinguish skipped lookups, failed or partial lookups and a completed search with no matching tag.

## Policy ownership (Q27)

Developers control the review. Repository settings express project preferences. A block applies to the current review under its effective policy. Organization-wide enforcement and shared presets are outside Phase 5.

## Checks and reporting (Q1, Q3–7, Q20–21, Q25, Q31-1, Q39–40)

Let developers set each supporting check independently. Keep the existing vulnerability decision rules.

| Key | Default | Condition |
| --- | --- | --- |
| `go_requirement` | `warn` | The target requires a newer Go version than the staged project declares. |
| `retraction` | `warn` | The module author retracted the target version. |
| `release_age` | `info` | The target is younger than the configured minimum. |

- `off` skips the check and omits its results. Keep the effective level and source in JSON. Ignore even an explicitly supplied evidence file for that check. Preserve evidence needed by other checks.
- `info` appears in JSON and in terminal output with `--verbose` only. Omit it from Suggested checks. This changes the default visibility of some existing details.
- `warn` distinguishes observed violations from missing evidence in ordinary output, JSON and Suggested checks. The check alone cannot block.
- `block` also prevents approval on a violation or when required evidence cannot establish the result. Distinguish missing or stale evidence from an observed violation.

Report every blocking reason in text and JSON. For completed reviews, select the first applicable exit status in this order.

1. `3` for incomplete required evidence or unsupported scope.
2. `4` for newly reported vulnerabilities or any observed violation at `block`.
3. `0` for approval.

This broadens [CLI status 4](../specs/cli.md) while preserving the [precedence of 3 over 4](../specs/offline-vuln.md). Hooks can propagate one status for observed violations. Consumers that identify vulnerabilities by status alone must migrate before the first new check can block. Keep execution failures, invocation errors and interrupts separate.

For completed reviews, collect blocking reasons once. Derive the decision, exit status, terminal explanation and JSON from that collection. For blocked online reviews, derive [recovery guidance](../specs/cli.md#recovery-guidance) from the same reasons. Preserve side-specific OSV instructions and add next steps for supporting checks that block. Recovery explains a decision and cannot change it. Keep `recovery` absent on offline and allowed reviews.

Use `blocking_reasons[].code` to classify the decision and `recovery[].reason` to identify the action. Link each change-specific action to the same `change_index`. Show the same guidance in terminal output. The following stable recovery codes apply only when the corresponding check blocks.

| Recovery reason | Next step |
| --- | --- |
| `go_requirement_exceeded` | Compare the staged project directive with the target’s Go requirement. Update the project toolchain or choose a compatible target. |
| `target_retracted` | Review the retraction rationale and choose another version. |
| `retraction_evidence_missing` | Supply retraction evidence for the named module. |
| `retraction_evidence_unavailable` | Check or replace the unreadable or invalid retraction file. |
| `retraction_evidence_stale` | Refresh the module’s observation before relying on the earlier result. |
| `release_too_recent` | Wait until the selected timestamp meets the threshold or choose an older version. |
| `release_timestamp_missing` | Supply a usable proxy or eligible GitHub timestamp for the exact target. Check the reported coverage gaps before retrying. |

### Go recovery

For [issue #57](https://github.com/gkzz/vee/issues/57), use the [Go comparison reason](../../internal/review/go_requirements.go) on the linked change. Only `project_go_too_low` establishes a violation. For that case use `go_requirement_exceeded` for both the block and recovery. For the other cases use the comparison reason as the recovery code and set `check` to `go_requirement` on the block.

| Comparison reason | Blocking code | Action |
| --- | --- | --- |
| `project_go_too_low` | `go_requirement_exceeded` | Identify the owning staged manifest and compare its directive with the target requirement. |
| `project_go_directive_missing` | `evidence_incomplete` | Add a valid Go directive to the owning staged manifest. |
| `project_go_directive_invalid` | `evidence_incomplete` | Correct the directive in that staged manifest. |
| `target_go_evidence_missing` | `evidence_missing` | Supply an observation for the exact After module and version. |
| `go_evidence_unavailable` | `evidence_incomplete` | Check the supplied file’s path and contents or replace it. |
| `target_go_directive_missing` | `evidence_incomplete` | Inspect the observed upstream manifest for that version. It lacks a Go directive. |

### Blocking reasons

Add a top-level JSON `blocking_reasons` array. Each entry has a stable `code` and, for a change-specific reason, a zero-based `change_index` into `changes`. Return an empty array on approval. Keep the existing `reasons` strings for display. Consumers should check for `advisory_newly_reported` in the array even when status `3` takes precedence.

For status `3`, use the following stable codes. Each evidence entry must include a `check` field with one of `go_requirement`, `retraction`, `release_age` or `vulnerability`. Omit `change_index` for review-wide reasons. Include only gaps that prevent approval.

| Incomplete review | Stable code |
| --- | --- |
| Required observation is missing | `evidence_missing` |
| Required observation fails the check’s freshness rule | `evidence_stale` |
| Other gaps in required coverage, including partial results | `evidence_incomplete` |
| Unsupported review scope | `unsupported_scope` |

For example, the first change has no usable timestamp under `block` with a positive threshold and `timestamp-required`. The second has stale retraction evidence at `block`. The illustrative JSON fragment shows both reasons for status `3`.

```json
{
  "blocking_reasons": [
    {"code": "evidence_missing", "check": "release_age", "change_index": 0},
    {"code": "evidence_stale", "check": "retraction", "change_index": 1}
  ]
}
```

Use these codes for observed violations even when status `3` wins.

| Observed violation | Stable code |
| --- | --- |
| Newly reported vulnerability | `advisory_newly_reported` |
| Target requires a newer Go version | `go_requirement_exceeded` |
| Target version was retracted | `target_retracted` |
| Target is younger than the minimum age | `release_too_recent` |

Keep release notes advisory. Use `[display].release_notes` (default `true`) to show them in verbose and JSON output. Hiding notes leaves age evidence and the review decision unchanged.

Show the effective level and its source in verbose and JSON reports. Later add a standalone inspection command, illustrated by `vee policy show --module github.com/my-org/foo`. Identify the matching override when applicable.

## Configuration (Q2, Q8–13, Q22–24, Q26, Q28–32)

Resolve each key independently. Highest priority first, even if the higher setting is less strict.

1. Dedicated CLI flags. The last occurrence of each flag wins.
2. Repository TOML at `.config/vee/config.toml` in the captured HEAD.
3. User TOML at `$XDG_CONFIG_HOME/vee/config.toml`, falling back to `~/.config/vee/config.toml` on Unix, including macOS.
4. Built-in defaults.

Use the project-over-user order from [mise configuration](https://mise.jdx.dev/configuration.html). Start with CLI flags for personal overrides. Defer environment settings and a separate override file. Keep the existing [offline evidence location](../specs/offline-vuln.md) unchanged.

[Secretlint’s CLI](https://github.com/secretlint/secretlint#usage) reads per-directory `.secretlintignore` files. The choice of Git snapshot for policy is specific to vee.

Read repository policy only by the blob object ID captured from HEAD or the selected index. Accept regular file modes `100644` and `100755`. Never read the working tree, follow links or enter submodules for policy. Return status `1` if the policy path in either snapshot is a symlink, gitlink, directory or other non-regular entry. Also return `1` if any ancestor blocks traversal, including a regular file, symlink or gitlink. An unobstructed missing path remains absent. As in the [Git snapshot contract](../specs/git-snapshot.md#implemented-contract), intent-to-add supplies no staged content.

Read user settings once and ignore unstaged repository edits. Check each source independently before merging, including values a higher priority source replaces. Check the resulting combinations separately for each module.

Check each TOML file against built-in defaults before combining sources. Check its shared settings first, then each override separately on top of those shared settings, even on a policy-only commit. A file that sets `release_age = "block"` must supply a threshold in the same shared settings or, for a blocking override, in that override or the file’s shared settings. A rule cannot rely on a sibling override matching. This keeps a user threshold of zero from silently disabling a repository block that omitted its threshold. Reject that repository file with status `1` regardless of user settings or CLI flags.

For concrete module paths, also check the final combination after applying all matching overrides in order. A policy-only review checks the individual rules without claiming to cover every possible overlap.

- **Effective policy** determines the current review. Merge defaults, user settings, the committed file and CLI flags in that order. Omit the repository layer for unborn HEAD or a missing file.
- **Prospective policy** checks a pending repository change. Merge defaults, the same user settings and the index file in place of the committed file. Omit the repository layer on deletion. Exclude invocation flags so a temporary override cannot mask an invalid future combination. Check shared settings even on a policy-only change and check matching overrides for each staged dependency target.

Report pending changes separately. Only the effective policy judges dependency changes. A staged edit can neither relax nor tighten the current checks. A configuration error in either merge prevents approval.

Extend [snapshot revalidation](../specs/git-snapshot.md#snapshot-revalidation) to include the policy path and its ancestors in both index captures. Preserve status `1` for changes or failed revalidation. A policy-only change requires validation and revalidation without network requests. Return `0` on success. Keep [network authorization](../specs/network-policy.md) independent. Configuration cannot grant permission for requests, provider execution or publication.

Skip absent files. Check syntax, keys, types and values. Return `2` for invalid arguments or an invalid combination introduced by CLI flags. Return `1` for unreadable files, invalid file settings or invalid combinations from files. Identify the affected policy and setting sources.

The proposed command `vee review --staged --release-age block --minimum-release-age 7d` sets the level and threshold independently.

Illustrative TOML for either file, including the later override feature.

```toml
[policy]
go_requirement = "warn"
retraction = "warn"
release_age = "block"

[display]
release_notes = true

[release_age]
minimum_release_age = "7d"
minimum_release_age_behaviour = "timestamp-required"

[[overrides]]
modules = ["github.com/my-org/*"]
minimum_release_age = "3d"
release_age = "off"
retraction = "block"

[[overrides]]
modules = ["github.com/my-org/foo"]
release_age = "warn"
```

Start with shared settings. Later, match each `modules` entry using Go’s [module.MatchPrefixPatterns](https://pkg.go.dev/golang.org/x/mod/module#MatchPrefixPatterns), as in `GOPRIVATE`. Any matching entry selects the override. A literal prefix also matches descendants. Within each file, apply matching overrides after shared settings in declaration order. Later entries replace only the levels and thresholds they specify. In this example, `github.com/my-org/foo` and its submodules get `warn` with a three-day threshold and `block` for retraction before higher-priority settings apply.

## Minimum release age (Q14–19, Q33–37)

Allow time for regressions and supply chain attacks to surface after publication. Age alone cannot establish safety. Check additions, upgrades and downgrades, including prereleases and pseudo-versions. Skip removals.

Default to `info` with no threshold (`null` in JSON, omit the TOML key). Report the selected timestamp, source, elapsed time and gaps in coverage. A staged version is already pinned. The [mise age setting](https://mise.jdx.dev/configuration/settings.html#minimum_release_age) targets version selection. Follow [Renovate’s default](https://docs.renovatebot.com/configuration-options/#minimumreleaseage) and let projects opt into a delay.

Use mise duration syntax, including `s`, `m`, `h`, `d`, `w` and `y`. A zero duration (`"0"` in TOML) disables an inherited threshold. Reject `block` without a threshold during file checks and after merging. The CLI can reuse a positive threshold. Zero disables enforcement only when its source has equal or higher priority than the blocking level. Return `2` if a CLI request for `block` inherits zero from a file. With zero, or an omitted threshold at `info` or `warn`, show age or missing coverage without a violation. The level still controls visibility. A positive threshold cannot enable an `off` check. Compare elapsed time at full precision. Equality passes.

In JSON, report the configured level, threshold and enforcement state. Set `enforced` to `true` only for `block` with a positive threshold. This describes whether the rule can block, independently of the outcome. For example, an explicit opt-out produces this illustrative fragment.

```json
{
  "level": "block",
  "minimum_release_age": "0",
  "enforced": false,
  "reason": "threshold_disabled"
}
```

Follow the [Renovate Go datasource](https://docs.renovatebot.com/modules/datasource/go/#release-timestamps). Its [documented precedence rule](https://github.com/renovatebot/renovate/blob/0058dd37c0df57ccbb52e23c29886cad1a92d4e0/lib/modules/datasource/go/readme.md#L24-L40) selects the GitHub source before comparing its timestamp with proxy time.

1. Start with Go Proxy `Time` from [version metadata](../specs/version-metadata.md). An old commit may receive a new tag.
2. Select GitHub Release publication time if available. Otherwise use annotated tag creation time. Lightweight tags have no separate creation time.
3. Use that candidate only if proxy time is absent or the candidate is later. For example, a Release on day two wins over a tag on day three when proxy time is day one.

Keep acquisition times visible. Do not expire age observations after 24 hours. A past listing may miss later publications. Preserve separate freshness rules for other checks.

`timestamp-required` requires a usable timestamp from any eligible source. Proxy time alone qualifies even at `block`. In text and JSON, distinguish proxy creation, annotated tag creation and Release publication. Report GitHub coverage separately from the selected source. When only proxy time is available, state that publication time is unknown.

For example, a 30-day-old proxy timestamp meets a seven-day threshold even if a tag appeared yesterday and the evidence missed it. Report that the proxy timestamp meets the threshold. Do not claim seven days have passed since publication. If a later observation supplies yesterday’s annotated tag time and no Release exists, the same check now blocks.

With a positive threshold and no usable timestamp, report unknown. Follow [Renovate’s missing timestamp options](https://docs.renovatebot.com/configuration-options/#minimumreleaseagebehaviour). Under `timestamp-required` (proposed default), warn at `warn` and return `3` at `block`. Under `timestamp-optional`, report the gap without a violation or block. Neither mode turns missing evidence into an observed age.

Apply the same threshold to security fixes. For urgent updates developers can explicitly set `--minimum-release-age 0` for the invocation or use a module override. Report the effective threshold and source. Vulnerability checks remain independent.

## Draft GitHub issues

Parent proposal — Let developers configure independent checks for staged Go dependency reviews.

Suggested sub-issues, in delivery order. Each slice should update its contract, tests and implementation together. Use local fixtures and controlled clocks.

1. Ship CLI policy for Go requirements with the status `4` migration guide and JSON contract. Update the CLI and hook specifications together before broadening status `4`. Test online recovery for `go_requirement_exceeded` and the same block offline without recovery. Complete the Go evidence cases in #57 before shipping this step. Test hook status propagation and JSON codes for missing, stale and incomplete evidence and unsupported scope. Show consumers how to detect `advisory_newly_reported` separately from `go_requirement_exceeded`. Test each alone, both together and both alongside status `3`. Keep every reason when status `3` wins. Cover all four levels, skipped reads, verbose output and provenance.
2. Load user TOML. Test paths, invalid settings and repeated flags.
3. Load committed policy and check staged changes. Test regular blob reads and reject non-regular policy paths and obstructed ancestors in HEAD and the index without reading external files. Test both merges, invalid staged settings hidden by CLI flags, repository precedence, unborn HEAD, staged relaxation and deletion, unstaged edits, mid-review changes and policy-only reviews without network access.
4. Apply policy to retractions and separate release notes display. Test recovery for retracted targets and missing, unusable or stale evidence. Test hidden notes separately.
5. Check proxy age. Test recovery for a young target and a missing required timestamp. Verify that an optional timestamp gap adds no recovery step. Test a repository block without a threshold when the user sets zero. Cover explicit CLI opt-outs, JSON enforcement state, duration parsing, both missing timestamp modes, the exact cutoff and security fixes with and without explicit overrides.
6. Add GitHub evidence. Use a controlled transport to verify outbound fields, request limits, timeouts and prohibited requests. Test additions, downgrades, prereleases, offline review, mapping priority, submodules, vanity paths, pseudo-versions, denied requests, competing timestamps, older observations and proxy-only approval followed by a blocking tag observation.
7. Merge prefix overrides. Test a policy-only change with an unmatched blocking override that lacks a threshold. Cover shared thresholds, nested modules, overlapping rules and source priority.
8. Show effective module policy before review. Check consistency with review reports.

## Outside this design review

- [Issue #53](https://github.com/gkzz/vee/issues/53) covers how to repair or delete invalid policy in HEAD through a pre-commit hook.
- [Issue #54](https://github.com/gkzz/vee/issues/54) covers mise duration compatibility and the Renovate release age buffer. The duration examples and exact cutoff above remain provisional.
- [Issue #55](https://github.com/gkzz/vee/issues/55) covers empty and malformed module patterns.
- [Issue #56](https://github.com/gkzz/vee/issues/56) covers how to display proxy version age alongside the age used for policy.

## Other open questions

- How should the inspection command select committed configuration outside a repository?
- Confirm the proposed delivery order.
