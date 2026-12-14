# Reviewing historical Go updates in saml-learning

We replayed two public updates in separate disposable clones of [saml-learning](https://github.com/gkzz/saml-learning). These were historical replays with current evidence. They do not reconstruct the OSV database at merge time.

## Setup

We built vee with `go build -buildvcs=false -o ../vee ./cmd/vee` at `30eb666` with Go 1.26.0 on Linux x86-64 (WSL2) and Git 2.56.1. We disabled VCS stamping after the local build failed to read VCS status. For each trial we checked out the parent and staged the original `go.mod` and `go.sum`. The resulting Git tree matched the update commit.

| Trial | Update | Parent | Staged declarations |
| --- | --- | --- | --- |
| 2 | [3960aee](https://github.com/gkzz/saml-learning/commit/3960aee6b925a9a932231b579920157036a531fc) | `f0e6bd5` | etree v1.7.0 → v1.8.1 |
| 3 | [8ec91e2](https://github.com/gkzz/saml-learning/commit/8ec91e20a8ddc00ad754ebf8a9377b02f1a6c89c) | `e05a6f1` | etree v1.5.0 → v1.6.0, clockwork v0.2.2 → v0.5.0, goxmldsig v1.4.0 → v1.6.0 |

Trial 3 also raised the project's Go directive from 1.22 to 1.23.0. The updates differ in project revision and dependency versions as well as target count.

## Initial attempts

An agent ran `vee review --staged --allow-osv --format json` in each clone. Neither invocation approved any coordinates. Both returned `BLOCK` (exit 3) because each version lacked approval (`target_not_authorized`). Both JSON reports listed zero query targets. We infer zero OSV requests from the [protocol](../specs/online-osv.md). We did not trace HTTP traffic.

| Trial | Start (UTC) | CLI wall time | Target flags in recovery guidance | Suggested checks |
| --- | --- | --- | --- | --- |
| 2 | 2026-12-14 15:16:22.894 | 27.4 ms | 2 | 1 |
| 3 | 2026-12-14 15:16:22.947 | 27.9 ms | 6 | 3 |

## Approved attempts

Before approving the targets, the developer asked what OSV would receive and whether the project’s own module path would appear. The agent explained the payload and listed the public dependencies. The developer approved both lists together. The agent assembled and ran each approved command once, with zero corrections and zero retries after approval.

We did not measure human approval time. The interval between attempts includes discussion, agent work and environment setup. It cannot tell us how long a developer would take to enter or verify the flags.

| Trial | Start (UTC) | CLI wall time | Approved targets | Estimated requests (batch / continuation / details) | Suggested checks |
| --- | --- | --- | --- | --- | --- |
| 2 | 2026-12-14 15:25:32.702 | 592.4 ms | 2 | 1 / 0 / 0 | 1 |
| 3 | 2026-12-14 15:25:33.318 | 1270.1 ms | 6 | 1 / 0 / 3 | 5 |

Within each trial, the JSON reports had identical `head` and `index` values. Each version had one result page. Trial 3 also recorded three advisory detail observations. Both reviews returned `ALLOW` (exit 0) with no newly introduced advisories in the checked declarations.

The following records include the commands, timings, exit codes and JSON reports. We replaced the local executable path with `vee`. Each approved command includes the exact public coordinates for that invocation. Review the [disclosure rules](../specs/online-osv.md#plan-and-authorize) before any new run.

- Trial 2 — [initial](saml-dogfooding/3960aee-initial.json) and [approved](saml-dogfooding/3960aee-approved.json)
- Trial 3 — [initial](saml-dogfooding/8ec91e2-initial.json) and [approved](saml-dogfooding/8ec91e2-approved.json)

## Supporting checks

Each report included one `supporting_gaps` suggestion per changed declaration covering Go requirements, version metadata, retractions and release notes. Trial 2 had one such suggestion and trial 3 had three. After approval, trial 3 also had two `still_reported` suggestions, one for etree and one for goxmldsig, bringing the total to five.

We checked the target versions separately using the temporary Go module cache populated by `go mod download` from `proxy.golang.org`. These checks did not contribute to the CLI decision.

For each target below, we read the `go` directive in `$GOMODCACHE/<module>@<version>/go.mod` and the `Version` and `Time` fields in `$GOMODCACHE/cache/download/<module>/@v/<version>.info`.

| Trial | Module | Version | Go directive | Version date (UTC) |
| --- | --- | --- | --- | --- |
| 2 | `github.com/beevik/etree` | v1.8.1 | 1.23.0 | 2026-09-23 |
| 3 | `github.com/beevik/etree` | v1.6.0 | 1.23.0 | 2025-08-22 |
| 3 | `github.com/jonboulle/clockwork` | v0.5.0 | 1.21 | 2024-11-29 |
| 3 | `github.com/russellhaering/goxmldsig` | v1.6.0 | 1.23.0 | 2026-03-18 |

The staged Go directives (1.25.0 in trial 2 and 1.23.0 in trial 3) meet those declared minimums. We did not compare all prior requirements or verify upstream retractions and release notes.

In trial 2, vee classified GO-2026-6817 as resolved for the updated etree declaration. In trial 3, vee still reported four advisory identities for etree and one for goxmldsig. The two extra suggestions asked us to verify mitigations for those dependencies. We did not assess mitigations or runtime reachability.

## Project verification

We checked the index tree against the update commit and checked for unstaged and untracked inputs before and after each build and test. We found no differences. We used Go 1.26.0 with `GOTOOLCHAIN=local` and `GOPROXY=off` after populating a temporary module cache from the public Go proxy.

| Command | Trial 2 | Trial 3 |
| --- | --- | --- |
| `go build -mod=readonly ./...` | Passed | Passed |
| `go test -mod=readonly -count=1 ./...` | Passed | Two failures |

The default cache was read-only, and the sandbox prevented a local test server from listening. The table reports runs with a writable cache and loopback access for tests.

In trial 3, `TestXswPermutationSevenIsRejected` and `TestXswPermutationEightIsRejected` expected an error ending in `Signature could not be verified`. Both received an error ending in `crypto/rsa: verification error`. Both still rejected the input.

We ran `go test -mod=readonly -count=1 -run '^TestXswPermutation(Seven|Eight)IsRejected$' -v .` on the unchanged parent `e05a6f1`. Both tests passed. The comparison does not isolate a single dependency as the cause. The [review policy](../specs/cli.md#default-policy-and-exit-status) does not assess test compatibility.
