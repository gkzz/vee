# Configurable upgrade review policy

Proposed, 2026-12-14. These notes record interview decisions for [Phase 5](../roadmap.md#phase-5--upgrade-review-policy). The [current specifications](../specs/README.md) still govern the CLI. The interview is open. Confirm the scope and issue breakdown before filing GitHub issues.

## Resume at Q38

How should vee map Go modules to GitHub repositories and tag prefixes for release age? Consider reusing explicit release notes mappings, inferring paths or combining both approaches. This decision remains open.

## Policy ownership (Q27)

Developers control the review. Repository settings express project preferences. A block applies to the current review under its effective policy. Organization-wide enforcement and shared presets are outside Phase 5.

## Checks and reporting (Q1, Q3–7, Q20–21, Q25, Q31-1, Q39–40)

Let developers set each supporting check independently. Keep the existing vulnerability decision rules.

| Key | Default | Condition |
| --- | --- | --- |
| `go_requirement` | `warn` | The target requires a newer Go version than the staged project declares. |
| `retraction` | `warn` | The module author retracted the target version. |
| `release_age` | `info` | The target is younger than the configured minimum. |
| `release_notes` | `info` | Information only. Reject `warn` and `block`. |

- `off` skips the check and omits its results. Keep the effective level and source in JSON. Ignore even an explicitly supplied evidence file for that check. Preserve evidence needed by other checks.
- `info` appears in JSON and in terminal output with `--verbose` only. Omit it from Suggested checks. This changes the default visibility of some existing details.
- `warn` distinguishes observed violations from missing evidence in ordinary output, JSON and Suggested checks. The check alone cannot block.
- `block` also prevents approval on a violation or when required evidence cannot establish the result. Distinguish missing or stale evidence from an observed violation.

Report every blocking reason in text and JSON. For completed reviews, select the first applicable exit status in this order.

1. `3` for incomplete required evidence or unsupported scope.
2. `4` for newly reported vulnerabilities.
3. `5` for other policy violations.
4. `0` for approval.

Preserve the existing [precedence of 3 over 4](../specs/offline-vuln.md). Keep execution failures, invocation errors and interrupts separate.

Show the effective level and its source in verbose and JSON reports. Later add a standalone inspection command, illustrated by `vee policy show --module github.com/my-org/foo`. Identify the matching override when applicable.

## Configuration (Q2, Q8–13, Q22–24, Q26, Q28–32)

Resolve each key independently. Highest priority first, even if the higher setting is less strict.

1. Repeated CLI flags, for example `--policy go_requirement=block --policy retraction=warn`.
2. User TOML at `vee/config.toml` under Go's user configuration directory.
3. Repository TOML at `.config/vee/config.toml` in the Git index.
4. Built-in defaults.

A staged policy change can relax a rule in the same review. Ignore unstaged edits. Defer alternate paths such as `.vee.toml`. Keep [network authorization](../specs/network-policy.md) independent. Configuration cannot grant permission for requests, provider execution or publication.

Read configuration once at startup. Changes take effect on the next run. Keep existing manifest snapshot checks unchanged and exclude policy files from revalidation. A review can finish under different settings from those staged at completion.

Skip absent files. Check syntax, keys, types and individual values in each source even when a higher priority source overrides them. Check combinations such as a required threshold after merging. Return exit 2 for invalid CLI arguments, including duplicate policy keys. Return exit 1 for unreadable existing files, invalid file settings or inconsistent merged settings. When only the staged policy changes, check it without network requests and return 0 on success.

The proposed command `vee review --staged --policy release_age=block --minimum-release-age 7d` sets the level and threshold independently. Both follow the same precedence.

Illustrative TOML for either file, including the later override feature.

```toml
[policy]
go_requirement = "warn"
retraction = "warn"
release_age = "block"
release_notes = "info"

[release_age]
minimum_release_age = "7d"
exempt_security_fixes = false

[[overrides]]
modules = ["github.com/my-org/**"]
minimum_release_age = "3d"
release_age = "off"
retraction = "block"

[[overrides]]
modules = ["github.com/my-org/foo"]
release_age = "warn"
```

Start with shared settings for all modules. Later support exact paths and globs. A single star stays within a path segment. A trailing `/**` matches the parent itself and descendants at any depth. Overrides can change levels and thresholds. The security exemption applies across modules and follows normal source precedence. Exclude regular expressions and negation. Within each file, merge matching overrides in order. Later entries replace only the keys they specify. In this example, `github.com/my-org/foo` gets `warn` with a three-day threshold for age and `block` for retraction before higher-priority settings apply.

## Minimum release age (Q14–19, Q33–37)

Allow time for regressions and supply chain attacks to surface after publication. Age alone cannot establish safety. Check additions, upgrades and downgrades, including prereleases and pseudo-versions. Skip removals.

Require an explicit `minimum_release_age` for `warn` or `block`. Allow `info` without a threshold. Accept one positive integer followed by `m`, `h`, `d` or `w`. A day is 24 hours and a week is 168 hours. Reject zero, negative values, fractions and combined units. Compare elapsed time at full precision. Equality passes.

1. Start with the Go Proxy version creation time in [version metadata](../specs/version-metadata.md), following the [mise Go backend](https://github.com/jdx/mise/blob/main/src/backend/go.rs). An old commit can receive a new tag. This timestamp alone cannot establish publication time.
2. For GitHub modules, supplement proxy evidence as in the [Renovate Go datasource](https://docs.renovatebot.com/modules/datasource/go/). Renovate prefers Release publication when both GitHub times exist. Phase 5 proposes a different selection rule. Use the latest available time among the proxy timestamp, GitHub Release publication and annotated tag creation. Lightweight tags lack an independent creation time. Require explicit authorization for acquisition.

Proxy evidence has no expiry. GitHub Release and annotated tag observations each expire after 24 hours from acquisition. Report the selected timestamp, its source and missing or stale observations in text and JSON, subject to the level’s visibility rules.

If GitHub evidence is unavailable, use the proxy time when available. If stale GitHub evidence still indicates a version younger than the threshold, preserve that observation and report an unknown result instead of approving from proxy evidence. With no usable timestamp the result is also unknown. Show unknown results at `info`, warn at `warn` and return 3 at `block`.

The security exemption defaults to false. Only when developers enable `exempt_security_fixes` may vee waive the age rule. A same-module update qualifies when complete before and after evidence shows at least one resolved advisory and no newly introduced advisory. Continuing advisories do not prevent the exemption. Incomplete evidence cannot grant it. Keep the observed age result and report the exemption reason and setting source in text and JSON. Preserve all other checks.

## Draft GitHub issues

Parent proposal — Let developers configure independent checks for staged Go dependency reviews.

Suggested sub-issues, in delivery order. Each slice should update its contract, tests and implementation together. Use local fixtures and controlled clocks.

1. Apply CLI policy to Go requirements. Test all four levels, missing evidence, skipped reads, verbose and JSON output, provenance and simultaneous blocking reasons.
2. Load user TOML. Test missing files, invalid settings and per-key CLI precedence.
3. Load staged repository TOML. Test conflicting index and working tree content, user precedence and absence of implicit network requests.
4. Apply policy to retractions and release notes. Cover stale observations and unsupported levels.
5. Check the age threshold using proxy evidence. Test duration parsing, missing timestamps and the exact cutoff.
6. Support opt-in exemptions for qualifying security fixes. Test the disabled default. Test partial resolution, mixed new and resolved findings, incomplete coverage and unrelated modules.
7. Refine age with GitHub evidence. Test late tags, later releases and unavailable sources.
8. Merge exact and glob overrides. Test nested modules, overlapping rules and source priority.
9. Show effective module policy before review. Check consistency with review reports.

## Other open questions

- How should the inspection command select staged configuration outside a repository?
- Confirm delivery order, especially whether the security exemption must ship with the first blocking age check.
