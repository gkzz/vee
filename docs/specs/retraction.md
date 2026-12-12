# Go module retraction evidence

`vee evidence retraction --staged --allow-module MODULE --out FILE` collects evidence for the target versions of supported staged Go dependency additions and version changes. It uses the [shared acquisition contract](go-requirements.md#acquisition-and-acceptance) for authorization, private paths, transport, diagnostics, Git validation, output protection, atomic replacement and exit status. Acquisition groups authorized targets by module. Removals need no evidence.

For each module, get `/@v/list` from the public Go Module Proxy. Choose the highest compatible release, or the highest compatible pre-release if there are no releases. Ignore duplicate entries and pseudo-versions. Reject invalid version entries and lists containing `+incompatible`. When there are no usable tags, report the lookup as incomplete. The supported subset follows the [Go Modules Reference](https://go.dev/ref/mod#go-mod-file-retract). Modules without usable tags and targets with `+incompatible` are outside the supported scope. Fetch the selected version's `.mod` even when that version retracts itself. Each GET counts toward the shared budget of 64. Both steps share a 30-second network deadline, 5-second per-request timeout and 64 KiB per-response limit. vee rejects a plan requiring more than 64 requests before connecting when there are more than 64 authorized modules. Within the budget, a failed retrieval leaves that module unevaluated and the output retains other valid observations. vee rejects an incomplete HTTP body or oversized list before selecting the source.

## Local evidence

Schema 1 has a `modules` array with one record per module. Records contain `module`, `version_list` (the version tokens from the response, in response order), `source_version`, `go_mod` (original UTF-8 content), `list_source`, `source`, `started_at`, `observed_at` and `acquired_at`. The timestamps record command start, complete list receipt and complete manifest receipt. The reader checks their order and rejects future observations. The acquisition writes valid observations and diagnoses failures on standard error. Prepared evidence requires a trusted local source.

## Offline review

Pass `--retraction-evidence FILE` to `vee review --staged`. Review reselects the source from the recorded list, validates the module directive and parses the recorded manifest with strict syntax checks. A malformed manifest or an unsupported directive makes the evidence unavailable. It evaluates the staged target against single-version directives and inclusive intervals. Pseudo-version targets can match intervals. The manifest keeps the full comments. The report shows the first nonempty rationale from the matching directives on one line. vee removes non-printing characters and limits the displayed text to 256 characters plus an ellipsis.

Terminal output and the JSON `changes[].retraction` object report `RETRACTED` or `NOT_RETRACTED` as of `observed_at`, with provenance. A fresh positive match includes a review notice. Missing or unusable evidence yields `UNKNOWN`. Evidence older than 24 hours at `evaluated_at` yields `UNKNOWN` with reason `retraction_evidence_stale`. A stale positive match retains the prior observation and rationale in `prior_result` and `rationale`. Dependency removals report `NOT APPLICABLE`. Retraction is advisory and has no effect on policy or exit status.

## Acceptance

- Verify multi-request acquisition, module deduplication, source ordering, budget, authorization and protected output with a controlled transport.
- Verify boundary matches, self-retraction, invalid sources, unsupported resolution, stale and absent evidence, and safe terminal output.
- Read acquired evidence in an offline staged review alongside vulnerability, Go version and release metadata evidence. Compare a published module fixture with the Go toolchain and verify unchanged Git inputs and existing review decisions.

## Verification

See the package specifications for [acquisition](internal/cli/README.md), [evidence handling](internal/evidence/README.md), and [review evaluation](internal/review/README.md).

The CLI contract test first returned exit 2 before the command existed. It now passes and verifies missing and invalid evidence in review. Controlled transport tests verify both requests and the 64-request budget, the allowlist and private paths, failed and incomplete responses, module deduplication, and protection against stale Git snapshots and unsafe output paths. Evidence and review tests cover source selection, manifest validation, interval boundaries, a pseudo-version match, self-retraction and safe rendering. The staged acceptance test checks the freshness boundary, both report formats, coexistence with the other evidence checks and unchanged Git inputs.

The [fsnotify fixture](../../internal/cli/testdata/retraction/fsnotify) contains public Go Module Proxy responses retrieved on 2026-12-11. With Go 1.27.5, a local `file://` Proxy, an empty module cache, and `GOSUMDB=off`, these commands selected v1.10.1 and reported v1.5.3 as retracted with the same rationale as vee:

```sh
go list -m -retracted github.com/fsnotify/fsnotify@latest
go list -m -u -json github.com/fsnotify/fsnotify@v1.5.3
```

A separate dogfood run staged an update of vee's `golang.org/x/mod` from v0.17.0 to v0.43.0 in a temporary repository. All three acquisition commands completed against the public Proxy. With network access blocked, the built CLI reported a minor upgrade, a compatible Go version and `NOT_RETRACTED` as observed from v0.44.0. The vulnerability input was a synthetic fixture. The index and manifest stayed unchanged during review.
