# Evidence contract proposal

The [evidence package](../../internal/evidence) reads [local vulnerability observations](offline-vuln.md#evidence-format) and [Go requirement evidence](go-requirements.md#local-input).

The accepted [online OSV profile](online-osv.md) defines the supported review design. The pinned scanner and shared database rules below apply to the earlier offline design.

## Coverage and provenance

Coverage is independent of findings. Complete means every expected item within the stated scope was covered. Partial retains usable results alongside omissions. Failed means collection was attempted but produced no usable result for that scope. NotChecked records an explicit skip or missing prerequisite. Record the subject and snapshot identity. Record the provider and retrieval time. Record the provider version and source or dataset identity when the profile exposes them. Record coverage and its reason. Track freshness separately and show the observation date. Preserve concrete causes such as `database_missing`, `version_unmapped`, `scan_timeout`, and `package_not_reported`.

## Required checks and provider planning

The review derives requirements from the [captured declaration changes](mvp.md#scope) before selecting or initializing a provider. Require comparable vulnerability evidence on both sides when a declaration or its effective target changes. Require the same evidence for potentially affected targets when their resolution changes. Record a side as absent if the evidence proves absence within the correlated declaration scope. That side satisfies the comparison prerequisite without a scan. Checksum-only, annotation-only and toolchain-only changes with unchanged vulnerability targets require no scan. vee derives requirements from declarations. Transitive findings and reachability are outside the MVP review scope.

An eligible target is a present, exact module/version that the validated provider contract can represent. Plan all eligible required sides, even if the other side cannot be checked. A completed scan establishes coverage only for the scope supported by the provider contract. Preserve coverage and findings independently. Keep reasons for local replacements and workspace-local modules. Also keep reasons for unresolved workspace or manifest correspondence. Record unsupported coordinates and explicit exclusions. Any of these states leaves a required side uncovered and blocks the default policy. This applies even with an empty execution plan. Repository configuration cannot waive coverage. The MVP has no user exclusion or policy override. A side proved absent and an input outside the stated review scope need no scan. An unchanged target needs no scan by itself.

A required comparison needs established correspondence and compatible scan context. Advisory identity must also be unambiguous where relevant. If any of these prerequisites fails, record Unknown and block even if the underlying scans completed. A complete comparable pair with no advisory candidates satisfies the comparison. An Unknown outside a required comparison carries no policy implication. See [exit rules](cli.md#default-policy-and-exit-status).

## Vulnerability observations and comparisons

Use one established provider to determine advisory applicability. For the pinned local scanner design, use the following collection and comparison rules. vee validates the supported input and execution profile, then records what the detector reported. Record provider and version, detection mode, immutable database identity, snapshot identity, scope, target identity when available, coverage, limitations and execution status.

| Situation | Observation |
| --- | --- |
| Valid provider finding | Reported. Preserve it when a separate part of collection fails. |
| Supported scope completed with no finding | No finding reported within that scope and database revision. |
| Explicit skip, unsupported input or unavailable prerequisite | NotChecked with reason. A required side remains incomplete. |
| Invalid or uninterpretable result, missing scope, partial result or failed execution | Unknown where evidence is missing. Keep validated observations and the actual execution and coverage states. |

Accept a no-finding observation when the supported input and scope are established, the pinned provider and database are known, and the structured result and execution status meet the profile. A known limitation that invalidates this observation makes the affected evidence incomplete. Exit success or an empty result alone cannot establish scope. vee relies on the validated contract for internal lookup behavior.

A snapshot-only provider reports snapshot coverage. Map its observations to declaration requirements only when the profile establishes the relationship between scan scope and the required declaration scope. A wider or different graph alone cannot establish that relationship. Report an unsupported mapping as incomplete. Keep scope and positives even when finer coverage cannot be derived.

Compare compatible observations from the same provider profile, scan mode, scope and read-only database revision. Establish target and manifest correspondence where required. Match advisories by source ID first and explicit aliases second. Preserve original IDs and report ambiguous identity as Unknown.

An advisory counts as absent from a result when the comparable scan completed for the corresponding scope and reported no finding for that advisory. Other findings in the same result do not affect this check. An incomplete result cannot establish this absence.

| Comparison | Required evidence |
| --- | --- |
| Newly reported | After reports the finding. A complete, comparable Before result lacks that advisory, or the target is proven absent on Before. |
| No longer reported | Before reports the finding. A complete, comparable After result lacks that advisory, or the target is proven absent on After. |
| Still reported | Both sides report the finding under compatible conditions. |
| Unknown | A required side or correspondence cannot establish the comparison. |

A comparison says what the provider reported. It makes no claim about when a vulnerability arose, whether a fix exists, or whether vulnerable code is reachable. A declaration addition or deletion proves absence only within the correlated declaration scope. Valid captures and adequate replacement context are required. Local and unresolved targets cannot prove absence. Incomplete required coverage still blocks when some findings can be compared.

Use one read-only DB revision per review. Record its digest and acquisition time, and record the source update time separately when available. Older and undated revisions remain usable if the identity and other required checks hold. Show that newer advisories may be missing. See [manual preparation](network-policy.md#manual-scanner-preparation).

Bound time, input and output sizes. Accept complete validated records only where the protocol preserves their identity and provenance. A malformed or truncated result cannot establish completion. Keep trustworthy observations from completed records or the other side, including on cancellation when a report can still be emitted.

### Online OSV profile

[ADR 0008](../adr/0008-osv-query-results.md) defines the exception to the pinned provider and immutable database requirements. Record the endpoint, API version, observation times, scope, targets, coverage and returned advisory IDs. Record the server build and database revision as unknown.

Two present sides must have complete observations from the same review and initial batch. A side proven absent needs no lookup. Keep the existing correspondence and identity requirements. Incomplete lookups preserve validated findings and cannot establish that an advisory was absent. The [online OSV specification](online-osv.md) defines completion, identity checks and the wording of a complete empty result.

## Scanner adoption gate

Verify one pinned provider and its intended local execution profile before enabling it. Verify supported captured inputs, scan scope, database identity, structured output and exit semantics. Use independent positive and negative controls, plus an omitted or unsupported input, failed execution and partial output. Confirm that a clean result actually covers the expected scope. Keep fixtures for known defects that affect the profile. Constrain the profile, mark affected evidence incomplete, or reject the candidate when a defect invalidates the result.

Verify offline execution, resource limits and cancellation on the actual runtime. Record the provider version, inputs, database revision, expected scope and observed results. Require local data integrity and basic structural checks. Upstream matching tests and database curation belong to the provider. See [ADR 0005](../adr/0005-delegate-vulnerability-detection.md) for candidate status and historical investigations.

## Advisory enrichment

Reuse advisory details from structured detector output. Add a lookup only for needed details the detector omits. Report the source of IDs, aliases, summaries, references, affected and fixed versions, packages, symbols and withdrawals. These fields are source claims. They cannot override detector applicability. Preserve the finding if lookup fails. Keep conflicting claims and their sources visible. Tools sharing an advisory database do not provide independent corroboration.

Collect release and evidence of declared Go requirements for relevant changes even when detection returns no result or fails. Supporting evidence gaps appear in the report.

## Release evidence

Start with trusted local release data and an optional GitHub Releases adapter for user-mapped public repos. Bind the exact module path, upstream owner/repo and tag prefix. For upgrades include mapped versions in `(before, after]`. For downgrades show the same ascending interval with a downgrade label. Added or removed modules have one endpoint and no inferred range. Use Go semver, and report ambiguous prerelease, pseudo-version, submodule and major suffix mappings as limitations. Follow bounded pagination and keep release date, retrieval date, source URL and notes. Complete requires verified exhaustion of the requested interval within the GitHub Releases source. Report Partial if pagination hits the page or record budget while more results are possible. Keep the collected notes and the limit reason. This also applies when the processed pages contain no notes in the requested interval. Report Failed if the source could not be queried successfully at all. A source-specific no-match is distinct from inaccessible or incomplete results. Report Git tag discovery and Changelog as NotChecked. A Git tag may have no release, and a release tag may describe a different module. Label migration or deprecation text as upstream reports or keyword signals.

See [GitHub Releases](https://docs.github.com/en/rest/releases/releases), [pagination](https://docs.github.com/en/rest/using-the-rest-api/using-pagination-in-the-rest-api), [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and [whatsdiff changelog](https://whatsdiff.app/docs/cli-changelog).

## Compatibility evidence

Read version-specific upstream go.mod from a trusted input or local module cache using Go module path/version escaping. Check expected identity and distinguish missing files, missing directive, and malformed content. Compare upstream Go requirements for both endpoints and independently report project `go` and `toolchain` directives. Report the environment toolchain only when explicitly measured or provided. A newer required Go version prompts verification. Build compatibility and runtime compatibility have their own evidence scope. Vulnerable-code reachability also has a separate scope. These checks are NotChecked in the MVP.

See [Go module metadata](https://go.dev/ref/mod), [go.mod directives](https://go.dev/doc/modules/gomod-ref), and [Go toolchains](https://go.dev/doc/toolchain).
