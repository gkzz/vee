# ADR 0006. Separate evidence evaluation from review blocking policy

Status — Accepted for Phase 5a, 2026-12-12.

## Context

vee compares staged dependency declarations against offline observations. The default review requires complete, comparable vulnerability evidence and fails closed when that evidence is unavailable. This preserves the distinction between an unknown result and a completed check with no finding.

The provider investigations found that the tested [OSV-Scanner v2.7.1 profile](../research/osv-scanner-v2.7.1-profile.md) and [Grype v0.122.1 profile](../research/grype-provider-profile.md) could not always establish per-target lookup completion. Both profiles remain unadopted under the existing [scanner adoption gate](../specs/evidence.md#scanner-adoption-gate). Repeating provider searches before using the existing upgrade review capabilities would delay practical use without resolving the review policy question.

The required policy blocks when vulnerability coverage is unavailable. A developer may want to use version, Go, retraction, and release information while acknowledging the unknown vulnerability result.

## Decision

Keep evidence evaluation independent from blocking policy. Add an invocation-only vulnerability coverage setting with `required` and `advisory` values. The default remains `required`, and explicit `required` has the same outcome as omitting the option.

In `advisory` mode, report eligible coverage gaps as non-blocking warnings. The eligible cases are an absent default evidence file, missing required exact-coordinate observations, and stale or missing provider or dataset freshness metadata where timestamps are not contradictory. Preserve the original UNKNOWN results, valid observations, and reasons.

An explicitly selected evidence file that cannot be read or validated remains a blocking error. Contradictory provenance timestamps, ambiguous advisory identity, unsupported or ambiguous review scope, and fatal capture, parsing, revalidation, or output failures remain blocking. Confirmed newly reported advisories always block. Other review checks keep their current advisory behavior.

The review report records the selected policy, blocking reasons, and warnings. Keep JSON schema version 1 because these fields are an additive extension and existing field meanings do not change. Terminal and JSON output use the same report.

## Blocking decision flow

Evidence evaluation records what vee learned about the staged changes. Blocking policy uses those results to decide whether the changes can proceed. The diagram shows exit status precedence for a review that reached evidence evaluation.

```mermaid
flowchart TD
    evidence["Evidence evaluation<br/>PASS, FAIL, or UNKNOWN with findings and reasons"]
    mode["Coverage policy<br/>required by default, advisory by explicit choice"]
    classify["Collect blocking reasons and eligible warnings<br/>Preserve the evidence results"]
    fatal{"Fatal execution or snapshot revalidation error?"}
    incomplete{"Any incomplete blocker?"}
    introduced{"Any newly reported advisory?"}

    evidence --> classify
    mode --> classify
    classify --> fatal
    fatal -->|Yes| error["Review failed · exit 1"]
    fatal -->|No| incomplete
    incomplete -->|Yes| blockIncomplete["BLOCK · exit 3"]
    incomplete -->|No| introduced
    introduced -->|Yes| blockFinding["BLOCK · exit 4"]
    introduced -->|No| allow["ALLOW · exit 0"]
```

In `required` mode, an eligible coverage gap is an incomplete blocker. In `advisory` mode, the same result stays UNKNOWN and is reported as a warning. Warnings can appear alongside independent blockers. For example, an unsupported manifest still blocks even when a supported change has only a missing default evidence file.

## Trust boundary

Selecting `advisory` is an explicit caller decision for that invocation. It means the caller accepts a review with unknown vulnerability coverage. It does not turn UNKNOWN into PASS or assert that an upgrade has no vulnerabilities. Preserve evidence and coverage facts so the caller can see what the review established.

Repository configuration and environment variables do not select this mode. The default remains fail closed for existing scripts and hooks.

## Consequences

Developers can use the existing review evidence while seeing that vulnerability coverage is unknown. The mode supports informational review when evidence is missing or stale. It cannot replace a validated detector profile or completed evidence.

Status 3 remains when a non-waivable incomplete condition exists. Status 4 remains for confirmed newly reported findings when all other incomplete vulnerability coverage gaps are warnings. Status 3 retains precedence if an incomplete blocker and a new finding coexist.

## Phase sequencing

Phase 5a can proceed independently of automatic vulnerability acquisition. Phase 4 remains open. Resume Phase 4b only after a provider profile passes the existing adoption gate, including exact-target coverage, database error propagation, offline execution, stable result semantics, and bounded lifecycle checks. Then verify the producer and end-to-end review in Phases 4b and 4c.

Phase 5b can combine the existing evidence acquisition commands. Phase 5c can verify caller-managed pre-commit integration. Phase 5d can apply vee to real Go upgrades. Policies for other review checks require separate decisions.
