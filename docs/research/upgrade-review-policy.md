# Configurable upgrade review policy

Proposed, 2026-12-14. These notes revise the interview proposals after design review for [Phase 5](../roadmap.md#phase-5--upgrade-review-policy). The [current specifications](../specs/README.md) still govern the CLI. The interview is open. Confirm the scope and issue breakdown before filing GitHub issues.

## GitHub mapping for release age (Q38)

Prefer an exact [Schema 1 release notes mapping](../specs/release-notes.md). Require one for vanity paths such as `golang.org/x/mod`. Without a mapping, infer a repository only for direct `github.com/owner/repo` paths and their submodules. This proposal adds inference for age only. Release notes still require explicit mappings.

Follow [Go module version tags](https://go.dev/ref/mod#vcs-version). Strip a terminal major version suffix such as `/v2` from the module directory. Use an empty tag prefix at the repository root. For `github.com/owner/repo/lib/client/v2` at `v2.1.0`, look for `lib/client/v2.1.0` in `owner/repo`.

Skip GitHub lookups for pseudo-versions. For other versions require explicit module authorization, apply `GOPRIVATE` exclusions and verify public repository identity with [githubrepo](../specs/internal/githubrepo/README.md) before fetching release or tag data. A missing mapping for a vanity path leaves proxy evidence available.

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

This broadens [CLI status 4](../specs/cli.md) while preserving the [precedence of 3 over 4](../specs/offline-vuln.md). Hooks can propagate one status for observed violations. Consumers that identify vulnerabilities by status alone would need to inspect the reported reasons. Keep execution failures, invocation errors and interrupts separate.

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

Read user settings once. Check the staged policy separately and report pending changes. Apply them to later reviews once committed. This prevents a staged edit or deletion from weakening its own review and also delays stricter settings. With unborn HEAD or no committed file, fall back to user settings and defaults. Ignore unstaged edits.

Extend [snapshot revalidation](../specs/git-snapshot.md#snapshot-revalidation) to include the policy path and its ancestors in both index captures. Preserve status `1` for changes or failed revalidation. A policy-only change requires validation and revalidation without network requests. Return `0` on success. Keep [network authorization](../specs/network-policy.md) independent. Configuration cannot grant permission for requests, provider execution or publication.

Skip absent files. Check syntax, keys, types and values even in overridden settings. Return `2` for invalid CLI arguments and `1` for unreadable or invalid configuration files.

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

Use mise duration syntax, including `s`, `m`, `h`, `d`, `w` and `y`. A zero duration (`"0"` in TOML) disables an inherited threshold. With no positive threshold, every enabled level reports age only, even when the timestamp is missing. Keep the configured level’s visibility. Compare elapsed time at full precision. Equality passes.

Follow the [Renovate Go datasource](https://docs.renovatebot.com/modules/datasource/go/#release-timestamps).

1. Start with Go Proxy `Time` from [version metadata](../specs/version-metadata.md). An old commit may receive a new tag.
2. Select GitHub Release publication time if available. Otherwise use annotated tag creation time. Lightweight tags have no separate creation time.
3. Use that candidate only if proxy time is absent or the candidate is later. For example, a Release on day two wins over a tag on day three when proxy time is day one.

Keep acquisition times visible. Do not expire age observations after 24 hours. A past listing may miss later publications. Preserve separate freshness rules for other checks.

With a positive threshold and no usable timestamp, report unknown. Follow [Renovate’s missing timestamp options](https://docs.renovatebot.com/configuration-options/#minimumreleaseagebehaviour). Under `timestamp-required` (proposed default), warn at `warn` and return `3` at `block`. Under `timestamp-optional`, report the gap without a violation or block. Neither mode turns missing evidence into an observed age.

Apply the same threshold to security fixes. For urgent updates developers can explicitly set `--minimum-release-age 0` for the invocation or use a module override. Report the effective threshold and source. Vulnerability checks remain independent.

## Draft GitHub issues

Parent proposal — Let developers configure independent checks for staged Go dependency reviews.

Suggested sub-issues, in delivery order. Each slice should update its contract, tests and implementation together. Use local fixtures and controlled clocks.

1. Apply CLI policy to Go requirements. Test all four levels, missing evidence, skipped reads, verbose and JSON output, provenance and simultaneous blocking reasons.
2. Load user TOML. Test paths, invalid settings and repeated flags.
3. Load committed policy and check staged changes. Test repository precedence, unborn HEAD, staged relaxation and deletion, unstaged edits, mid-review changes and policy-only reviews without network access.
4. Apply policy to retractions and separate release notes display. Test stale evidence and hidden notes.
5. Check proxy age. Test omitted and zero thresholds, duration parsing, both missing timestamp modes, the exact cutoff and security fixes with and without explicit overrides.
6. Add GitHub evidence. Test mapping priority, submodules, vanity paths, pseudo-versions, denied requests, competing timestamps, older observations and proxy fallback.
7. Merge prefix overrides. Test nested modules, overlapping rules and source priority.
8. Show effective module policy before review. Check consistency with review reports.

## Outside this design review

- [Issue #53](https://github.com/gkzz/vee/issues/53) covers how to repair or delete invalid policy in HEAD through a pre-commit hook.
- [Issue #54](https://github.com/gkzz/vee/issues/54) covers mise duration compatibility and the Renovate release age buffer. The duration examples and exact cutoff above remain provisional.

## Other open questions

- How should the inspection command select committed configuration outside a repository?
- Confirm delivery order and migration guidance for consumers of status `4`.
