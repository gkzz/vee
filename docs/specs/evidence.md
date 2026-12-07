# Evidence contract proposal

## Coverage and provenance

Coverage is independent of findings. Complete means every expected item within the stated scope was covered. Partial retains usable results alongside omissions. Failed means collection was attempted but produced no usable result for that scope. NotChecked records an explicit skip or missing prerequisite. Record subject, snapshot identity, provider and version, source or dataset identity, retrieval time, coverage and reason. Track freshness separately and show the observation date. Preserve concrete causes such as `database_missing`, `version_unmapped`, `scan_timeout`, and `package_not_reported`.

## Vulnerability observations and comparisons

Run the pinned official OSV-Scanner image in Docker. Build a per-side plan for exact versioned targets that can be established from staged declarations and applicable directives, and record exclusions with reasons. Verify the chosen input format, extractor, JSON and per-target coverage against the pinned image. If a planned check cannot run or its coverage cannot be established, preserve the reason and mark it incomplete. An empty result, an input inventory, or an exit code alone provides insufficient negative evidence.

| Situation | Observation |
| --- | --- |
| Valid active advisory matches | Affected, even if another part of collection fails |
| Package and version demonstrably checked and no active match | NoMatchInCheckedSources |
| Timeout, partial response with missing package, malformed result or ambiguous identity | Unknown where no validated observation exists |
| Explicit skip, unsupported input or missing database prerequisite | NotChecked, with reason |

Compare only observations from compatible scanner versions, scan modes, scope and immutable DB revision. Match advisories by source ID first and explicit aliases second. Keep original IDs, preserve withdrawn and modified semantics, and reject ambiguous/conflicting alias clusters as Unknown. Filter active findings according to the dataset and preserve source provenance. OSV Schema distinguishes aliases from relationships. Its ranges may express introduced, fixed, last_affected and limit events, with ecosystem or Git matching semantics. Reuse the scanner for applicability. Avoid counting overlapping OSV-derived results as independent corroboration.

For a comparable advisory, before-only means Resolved when the after side establishes a negative observation for that advisory after complete applicable checking, or a valid snapshot proves the dependency absent in scope. After-only means Introduced under the symmetric rule. Two validated positives yield Persisting within the comparable scope, even when unrelated results are incomplete. Missing negative coverage or incompatible scanner/DB context yields Unknown. An added/removed declaration can prove absence only in that manifest's declared scope with valid captures and adequate replacement context. A removed declaration can still appear in an unresolved selected graph. A local replacement or an unresolved target is not proven absence. When only one side is eligible, retain its observations and mark the comparison Unknown unless the counterpart is proven absent. Report planned check completion separately from comparison status. A comparison that is Unknown solely because a side is outside declared scope does not by itself stop the review. Limit all transition claims to the reviewed scope.

Use a single read-only DB revision per review with its digest and acquisition date when available. Report unknown freshness when the acquisition date is missing. A known age does not block comparison, and the MVP has no maximum DB age. Bound wall time, binary output and input sizes. Decode only complete validated records from a supported JSON envelope. Keep positive results from valid partial envelopes when their identity and provenance survive. Reject truncated or malformed JSON as a scan result and retain valid results already captured from the other side. On cancellation keep completed observations where a report can still be emitted.

Sources include the [OSV Schema](https://ossf.github.io/osv-schema/), [OSV quality guidance](https://google.github.io/osv.dev/data_quality.html), [OSV API](https://google.github.io/osv.dev/api/), [OSV-Scanner v2.5.1](https://github.com/google/osv-scanner/releases/tag/v2.5.1), [scanner output](https://google.github.io/osv-scanner/output/) and [offline mode](https://google.github.io/osv-scanner/usage/offline-mode/).

## Release evidence

Start with trusted local release data and an optional GitHub Releases adapter for user-mapped public repos. Bind the exact module path, upstream owner/repo and tag prefix. For upgrades include mapped versions in `(before, after]`, for downgrades show the same ascending interval with a downgrade label. Added or removed modules have one endpoint and no inferred range. Use Go semver, and report ambiguous prerelease, pseudo-version, submodule and major suffix mappings as limitations. Follow bounded pagination and retain release date, retrieval date, source URL and notes. Complete requires verified exhaustion of the requested interval within the GitHub Releases source. If the page or record budget stops pagination with more results possible, report Partial and retain the collected notes and limit reason, including when processed pages contain no notes in the requested interval. Report Failed if the source could not be queried successfully at all. A source-specific no-match is distinct from inaccessible or incomplete results. Report Git tag discovery and Changelog as NotChecked. A Git tag may have no release, and a release tag may describe a different module. Label migration or deprecation text as upstream reports or keyword signals.

See [GitHub Releases](https://docs.github.com/en/rest/releases/releases), [pagination](https://docs.github.com/en/rest/using-the-rest-api/using-pagination-in-the-rest-api), [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and [whatsdiff changelog](https://whatsdiff.app/docs/cli-changelog).

## Compatibility evidence

Read version-specific upstream go.mod from a trusted input or local module cache using Go module path/version escaping. Validate expected identity and distinguish missing files, missing directive, and malformed content. Compare upstream Go requirements for both endpoints and independently report project `go` and `toolchain` directives. Report the environment toolchain only when explicitly measured or provided. A newer required Go version prompts verification. Build or runtime compatibility and vulnerable-code reachability have their own evidence scope and are NotChecked in the MVP.

See [Go module metadata](https://go.dev/ref/mod), [go.mod directives](https://go.dev/doc/modules/gomod-ref), and [Go toolchains](https://go.dev/doc/toolchain).
