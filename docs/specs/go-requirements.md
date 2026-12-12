# Staged Go version requirements

Run `vee review --staged --go-evidence FILE` with a prepared local JSON file. This optional input has its own schema and is read directly by review. The [vulnerability evidence format and sync command](offline-vuln.md) follow their existing contract.

## Acquisition and acceptance

Run `vee evidence go --staged --allow-module MODULE --out FILE` to collect observations for staged changes. Repeat `--allow-module` for each public module you permit. Matching uses the exact, case-sensitive module path. Use a trusted output path. The output directory must already exist. Before sending requests, vee rejects paths in the worktree or Git metadata and paths that would replace the Git index or its lock. Acquisition rejects a Git index that is a symbolic link, including a link with a missing target.

- Read supported changes from HEAD and the index, using the same manifest correspondence and Go check scope as review. Deduplicate exact module and version pairs across manifests. A missing endpoint needs no lookup. Skip module paths that match the process's `GOPRIVATE` patterns.
- Fetch only the [versioned .mod endpoint](https://go.dev/ref/mod#goproxy-protocol) from `https://proxy.golang.org`. Send the escaped module path and version for each authorized coordinate. Use direct HTTPS, reject redirects, and ignore proxy environment settings.
- Allow up to 64 distinct requests. Reject larger plans before sending requests. Limit each request to 5 seconds, the network phase to 30 seconds, and each response body to 64 KiB. Fetch sequentially.
- Check UTF-8 and each record using the local Evidence contract. Keep valid manifests without a go directive as observations with an unknown Go version. Report 404 and 410 as missing metadata. Report other unsuccessful responses, timeouts, and invalid manifests as failures.
- Report skipped or failed coordinates on standard error. Save successful observations in schema 1 with the source URL and the batch start time in UTC. Revalidate the staged snapshot before replacing the output atomically. A fatal error or a reported interruption preserves any existing output. Once the rename succeeds, the exit status reflects the acquisition result.
- Exit 0 on complete acquisition, including when there are no changed requirements. Exit 1 on incomplete acquisition or operational failure, 2 on invalid invocation, and 130 on interruption. Incomplete acquisition writes the valid subset, including an empty array if all targets were skipped or failed. Review uses its own existing exit codes.

## Local input

Schema 1 contains a `schema` number and a `modules` array. Each record contains `module`, `version`, `go_mod` (the original .mod content as a JSON string), `source` (its origin) and `acquired_at` (an RFC 3339 timestamp). In acquisition output, `acquired_at` records the batch start time passed to the command, not the time the individual response completed. The preparer supplies the source and exact version. Use a trusted source.

Valid files use canonical module coordinates without duplicates. Each manifest must declare the named module. Use dependency parsing rules for upstream metadata so directives that apply only to the main module do not affect the check. The observed go directive must be valid as written. A missing go directive provides no observed version. Acquisition times must be nonzero and no later than review time. Vulnerability database age limits do not apply to version-specific Go metadata.

## Review and acceptance

- For each changed supported declaration, look up each applicable endpoint by exact coordinate. Compare two observed directives using [Go version ordering](https://go.dev/doc/toolchain#version), including patch versions. Report increased, unchanged, decreased, or unknown.
- Compare the target directive to the owning project's staged `go` directive. Report `REVIEW REQUIRED` when the target exceeds it, `PASS` when the staged directive meets it, and `UNKNOWN` when either input is missing. A removal has no target and is not applicable. Unsupported declaration contexts remain unknown. Ambiguous correspondence between added and deleted manifests limits the Go check for those paths. Checks in other manifests can still produce results.
- Report the observed upstream values and the staged project directive. Label the Go check as advisory in terminal output and explain that advisory checks leave the decision unchanged. The build environment is outside the check.
- In schema 1 JSON, each change reports its owning manifest in `path` and its dependency in `module`. The change's `go_requirements` object contains `change`, `compatibility` and `reason` codes. It includes `project` when a staged project directive is available.
- Within `go_requirements`, include `before` and `after` only for available endpoint observations. Each observation contains `source`, `acquired_at` and a SHA-256 `mod_id`. Include `go_version` only when the upstream manifest declares it. An added or removed dependency has no observation for the absent endpoint.
- An unreadable or invalid Go evidence file leaves the Go check unknown and adds the optional top-level `go_evidence_error` diagnostic.
- Go evidence leaves the vulnerability result, policy reasons, decision and exit status unchanged. Go metadata can contribute a result when vulnerability evidence is unavailable.
- Read local files and the Git snapshots without downloads or writes. Unstaged edits have no effect.

## Illustrative input

```json
{
  "schema": 1,
  "modules": [
    {
      "module": "example.org/lib",
      "version": "v1.10.0",
      "go_mod": "module example.org/lib\n\ngo 1.25.0\n",
      "source": "https://proxy.golang.org/example.org/lib/@v/v1.10.0.mod",
      "acquired_at": "2026-12-09T00:00:00Z"
    }
  ]
}
```

## Implementation and tests

See the package specifications for [acquisition](internal/cli/README.md), [staged inputs](internal/staged/README.md), [evidence handling](internal/evidence/README.md), and [review evaluation](internal/review/README.md).

| Step | Source | Tests |
| --- | --- | --- |
| Acquire eligible .mod files and write schema 1 | [Acquisition command](../../internal/cli/go_acquisition.go) | [Acquisition and review integration](../../internal/cli/go_acquisition_test.go) |
| Validate local observations | [Go evidence reader](../../internal/evidence/go_requirements.go) | [Invalid inputs](../../internal/evidence/go_requirements_test.go) |
| Read the owning project's staged directive | [Manifest reader](../../internal/staged/changes.go) | [CLI integration](../../internal/cli/go_requirements_test.go) |
| Compare directives and report the advisory result | [Comparison](../../internal/review/go_requirements.go), [rendering](../../internal/review/report.go) | [Version ordering and dependency parsing](../../internal/review/go_requirements_test.go), [CLI integration](../../internal/cli/go_requirements_test.go) |

The CLI tests use [local module fixtures](../../internal/cli/testdata/go-requirements).

## Verification

The CLI integration test stages an upgrade between two published versions of `golang.org/x/mod` and uses local copies of their release-tag manifests. The [v0.17.0 manifest](https://raw.githubusercontent.com/golang/mod/v0.17.0/go.mod) declares Go 1.18. The [v0.43.0 manifest](https://raw.githubusercontent.com/golang/mod/v0.43.0/go.mod) declares Go 1.26.0. The test exercises terminal and JSON reports, missing evidence, a resolved advisory, and staged versus unstaged project directives. Unit tests cover version ordering and missing comparison inputs.

The CLI test first returned status 2 because the flag was absent. After implementation, it returned the expected policy statuses and reported the Go check in both formats. The full test suite passed with Go 1.27.4 in a separate network namespace created with `unshare -Urn`. Dependencies were cached and Go downloads were off. The test uses prepared advisory observations and the pinned module files.

The regression tests reproduced two failures before the fix. A manifest addition and deletion hid the Go check in a third, unchanged manifest path, and a Windows replacement path made upstream metadata unreadable on Linux. Both tests pass after the fix. The manifest regression now verifies that independent additions and removals allow the review when required evidence is complete. The [manifest move tests](git-snapshot.md#staged-review-verification) cover ambiguous correspondence separately. The second checks that dependency parsing preserves the reported version and content hash and rejects a version that the parser would rewrite.

The CLI regression tests decode JSON and verify the staged project version, endpoint provenance, and reasons. They verify `ALLOW` with an advisory that requires review and `BLOCK` with exit status 4 when a new advisory is reported and the Go check passes. The suite also covers added and removed dependencies, ownership across manifests, replacement directives, missing Go directives, and invalid evidence.

Before the display and diagnostic changes, the new assertions failed on the advisory label, decision explanation, and evidence error text. The full suite passed after those changes with Go 1.27.4 and module and toolchain downloads disabled.


## Verify acquisition

The acquisition command test first returned status 2 because the command was missing. The focused suite now passes. It covers staged manifest moves, deduplication, unstaged edits, coordinate escaping, the allowlist, private patterns, unsupported replacements, HTTP failures, redirects, invalid or oversized manifests, missing go directives, request limits and timeouts. It reads the generated file through review and checks that the index and unstaged manifest stay unchanged. It also checks protected destinations and preserves existing output when snapshot revalidation fails. The output path regression tests first reproduced an overwrite at the wrong path and status 130 after publication. Both now pass, verifying symlink resolution and the status of a completed write. Local tests substitute the HTTP transport.

Run the public Proxy check separately. It sends the exact versions v0.17.0 and v0.43.0 of `golang.org/x/mod` to the public Proxy.

```sh
VEE_TEST_PUBLIC_GO_PROXY=1 go test -count=1 ./internal/cli -run '^TestGoAcquisitionPublicProxy$'
```

The opt-in test passed with direct HTTPS and Go 1.26.0. Review showed the increase from Go 1.18 to Go 1.26.0 and kept the block decision with missing vulnerability evidence. The default test suite also passed under `unshare -Urn` with Go dependency and toolchain downloads disabled.
