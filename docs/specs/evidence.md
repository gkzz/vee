# Evidence contract

The [evidence package](../../internal/evidence) reads [local vulnerability observations](offline-vuln.md#evidence-format) and [Go requirement evidence](go-requirements.md#local-input).

The [online OSV profile](online-osv.md) defines the supported workflow. The [offline contract](offline-vuln.md) defines local evidence and freshness requirements.

## Coverage and provenance

Track coverage separately from findings. Preserve validated findings when a lookup fails partway through. Report the affected target, the source and the reason for incomplete coverage.

## Required checks and provider planning

Derive required comparisons from [staged declaration changes](git-snapshot.md#manifest-correspondence). Check each required present side. A proven absence within the corresponding declaration needs no lookup. An unsupported or unresolved change can block review even when there are no eligible targets. Repository settings cannot waive required coverage.

A required comparison needs established correspondence and compatible scan context. Advisory identity must also be unambiguous where relevant. If any of these prerequisites fails, record Unknown and block even if the underlying scans completed. A complete comparable pair with no advisory candidates satisfies the comparison. An Unknown outside a required comparison carries no policy implication. See [exit rules](cli.md#default-policy-and-exit-status).

## Vulnerability observations and comparisons

Establish target and manifest correspondence before comparing observations. Apply the identity rules for [OSV](online-osv.md) or [local evidence](offline-vuln.md#advisory-identity). Preserve original IDs and report ambiguous identity as Unknown.

An advisory counts as absent from a result when the comparable scan completed for the corresponding scope and reported no finding for that advisory. Other findings in the same result do not affect this check. An incomplete result cannot establish this absence.

| Comparison | Required evidence |
| --- | --- |
| Newly reported | After reports the finding. A complete, comparable Before result lacks that advisory, or the target is proven absent on Before. |
| No longer reported | Before reports the finding. A complete, comparable After result lacks that advisory, or the target is proven absent on After. |
| Still reported | Both sides report the finding under compatible conditions. |
| Unknown | A required side or correspondence cannot establish the comparison. |

A comparison says what the provider reported. It makes no claim about when a vulnerability arose, whether a fix exists, or whether vulnerable code is reachable. A declaration addition or deletion proves absence only within the correlated declaration scope. Valid captures and adequate replacement context are required. Local and unresolved targets cannot prove absence. Incomplete required coverage still blocks when some findings can be compared.

### Online OSV profile

[ADR 0008](../adr/0008-osv-query-results.md) allows comparison without a shared database revision. Record the endpoint, API version, observation times, scope, targets, coverage and returned advisory IDs. Record the server build and database revision as unknown.

Two present sides must have complete observations from the same review and initial batch. A side proven absent needs no lookup. Keep the existing correspondence and identity requirements. Incomplete lookups preserve validated findings and cannot establish that an advisory was absent. The [online OSV specification](online-osv.md) defines completion, identity checks and the wording of a complete empty result.
