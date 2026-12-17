# Local comparison and update discovery inventory

The first example in [PR #87](https://github.com/gkzz/vee/pull/87) asks whether a staged Go upgrade also lowers another dependency. vee already reads the old and new declarations from Git. Answering that question requires no Dashboard, registry credentials, advisory database or freshness policy.

This inventory records a source inspection of [vee at 713fb1c](https://github.com/gkzz/vee/tree/713fb1cfd49413a48e60a0cd16c9301ffd35e5a9) and [renodash at 7146b1f](https://github.com/gkzz/renodash/tree/7146b1fc3d2b698532980db8c8ec9275eee08769). The [trial below](#trial-on-the-proposed-xmod-update) tests the staged example with a separate build from PR #90. The [migration notes](../migration.md) cover the earlier staged review design.

## What can a local comparison use today?

| Question | Existing code | Limit |
| --- | --- | --- |
| Which versions changed? | [ReadChanges](../../internal/staged/changes.go) captures HEAD and the index. Each requirement change includes the manifest path, module, old version and new version. | The reader selects its own snapshots. It has no arguments for two arbitrary commits. |
| Did a manifest move? | [Manifest matching](../../internal/staged/manifests.go) uses module identity. The result distinguishes moves from conflicts. | Reading only the requirement rows can hide conflicts and unsupported inputs. An empty list alone cannot establish that nothing changed. |
| Which direction did the version move? | [classifyVersionChange](../../internal/review/version_metadata.go) handles additions, removals and Go semantic version ordering. | The classifier assumes valid inputs and labels equal precedence as unchanged. Different strings can have equal precedence or no reliable ordering. |
| Does the project pass review? | [Run](../../internal/review/review.go) builds a policy report around staged changes and evidence. | The [review exit status](../specs/cli.md#default-policy-and-exit-status) answers a separate question from which declarations changed. |

The staged example can start with `staged.ReadChanges`. The [review flow](../../internal/review/review.go) uses `prepareChanges` to flag unsupported module and version pairs before classification. A local diff can show both strings even when it cannot determine their order. A declaration alone cannot establish which version a build selects.

Before returning the report, `vee review` calls `RevalidationIssue` to check HEAD and relevant index entries against the captured snapshot. A standalone diff could reuse that check. How to report a changed snapshot remains open.

The [version tests](../../internal/review/version_metadata_test.go) and [manifest tests](../../internal/staged/manifests_test.go) provide examples for checking the existing behavior. Neither suite demonstrates a standalone diff command.

## What would a pull request add?

| Step | Evidence in renodash | Gap for vee |
| --- | --- | --- |
| Locate the Dashboard | The [issue client](https://github.com/gkzz/renodash/blob/7146b1fc3d2b698532980db8c8ec9275eee08769/internal/github/issue.go) reads a numbered issue. | Starting with a repository alone leaves the issue number unknown. |
| Find PR links | The [parser tests](https://github.com/gkzz/renodash/blob/7146b1fc3d2b698532980db8c8ec9275eee08769/internal/dashboard/parser_test.go) cover open PR controls and unknown controls. | A checkbox need not represent an open PR. Parsing the issue does not confirm current PR state. |
| Inspect checks | The [GraphQL client](https://github.com/gkzz/renodash/blob/7146b1fc3d2b698532980db8c8ec9275eee08769/internal/github/pr.go) reads PR state, matches check results to the PR head, and rejects head changes across pages, repeated cursors and malformed check data. | A failed check identifies what to investigate. It cannot establish which dependency caused the failure. |
| Compare revisions | [Resolve](https://github.com/gkzz/renodash/blob/7146b1fc3d2b698532980db8c8ec9275eee08769/internal/updatetarget/resolve.go) expects a repository, PR number, full base and head commit IDs and file snapshots. | The query can return a base branch name but omits the base commit ID. A branch can move between requests. |

The two GitHub clients also serve different purposes. vee's [repository lookup](../../internal/adapter/github/repository.go) checks public visibility and assumes the caller has permission for the request. That check grants no permission to read issues or PRs.

The main open question for PR comparison is which two commits to inspect. A comparison against the tip of the base branch can include changes made there since the branches diverged. A comparison from their merge base isolates changes on the PR side. Both require local Git objects that a checkout may lack.

## Trial on the proposed x/mod update

On 2026-12-16, an agent built [PR #90 at cbf57d1](https://github.com/gkzz/vee/commit/cbf57d19992a25c8393403900ae38a4cef9fb040) and ran it in a temporary clone of [vee at e00a543](https://github.com/gkzz/vee/tree/e00a543b9e6409a170790f4699b1c6ebf0fa8ae2). The trial used Go 1.26.0 and Git 2.56.1 on Linux amd64.

Applying the [Dashboard proposal](https://github.com/gkzz/vee/issues/8) changed two files but only one declared dependency. To prepare the update, the agent ran `go mod edit -require=golang.org/x/mod@v0.44.0` and `go mod tidy` with cached modules and `GOPROXY=off`.

| Staged files | Observed output from `vee diff --staged` | Exit |
| --- | --- | --- |
| Neither file | `No Go requirement changes.` | 0 |
| Only `go.sum` in an alternate index | `No Go requirement changes.` | 0 |
| Both files in either index | One upgrade in the root `go.mod` | 0 |

With both files staged, the command printed the following report.

```text
go.mod
  ↑ golang.org/x/mod  v0.43.0 → v0.44.0

1 changed requirement
```

The default index run left stderr empty. HEAD, Git status and the SHA-256 checksums of the index, `go.mod` and `go.sum` matched before and after the command.

The diff answered which declarations changed. To check compatibility, the agent ran `go test -count=1 ./...`, `go vet ./...` and a build of `./cmd/vee` with `-buildvcs=false` on the updated clone. All three passed. These checks exercised the main branch with the new dependency.

The trial did not query OSV, assess upgrade safety or measure how a developer would choose a version. The [installed CLI and hook trial](https://github.com/gkzz/vee/issues/83) remains separate.

## Installed CLI trial

On 2026-12-17, we installed [vee at 411a87a](https://github.com/gkzz/vee/commit/411a87a26e68118332eea91d09b136ab91f173ed) from a clean checkout with `go install ./cmd/vee` and a temporary `GOBIN`. We used Go 1.27.5 and Git 2.56.1 on Linux amd64. The binary's build metadata confirmed the revision and a clean tree.

### Mixed changes in garage-ui

We compared the [garage-ui dependency update](https://github.com/Noooste/garage-ui/commit/7df74cd7e8581733912dceb0a033974eaa0735c0) with [its parent](https://github.com/Noooste/garage-ui/commit/8f81c7ffea1d57cea19ad6205c32e848c24845eb). The update changed `Dockerfile`, `backend/go.mod` and `backend/go.sum`. All 32 changes came from the manifest.

In a temporary clone, we named the parent `main` and pointed HEAD at the update. We fetched both manifest blobs before comparison. We then disabled Git transports and lazy fetch with `GIT_ALLOW_PROTOCOL=` and `GIT_NO_LAZY_FETCH=1`.

```sh
vee diff main...HEAD
vee diff main...HEAD --format json
```

We also set HEAD to the parent and loaded the update into the index with `git read-tree`. We ran `vee diff --staged` and `vee diff --staged --format json`. Both reports matched their revision counterparts byte for byte.

| Upgrades | Downgrades | Additions | Removals | Total |
| --- | --- | --- | --- | --- |
| 15 | 6 | 4 | 7 | 32 |

All four commands returned 0 with empty stderr. JSON reported schema version 1, `complete: true` and no diagnostics. We checked all 32 module names and version pairs against the two manifests. The index checksum stayed the same across both staged commands.

The update raised `github.com/gofiber/fiber/v3` from `v3.0.0-rc.3` to `v3.1.0`. All six downgrades involved indirect requirements. For example, `github.com/cloudflare/circl` fell from `v1.6.2` to `v1.6.1`.

**Review decision for this trial.** We would hold the update for an explanation of the six lower versions. We would check which versions the build selects and ask for compatibility results before approval. The comparison alone cannot establish the cause or impact. We did not build garage-ui or change its upstream review.

### Staged x/mod update in vee

In a separate clone of the same vee revision, we repeated the [Dashboard update](#trial-on-the-proposed-xmod-update) with cached modules and `GOPROXY=off`. We staged `go.mod` and `go.sum` after installation.

Both staged formats returned 0 and showed one upgrade, `golang.org/x/mod` from `v0.43.0` to `v0.44.0`. JSON reported a complete comparison with no diagnostics. HEAD, Git status and the checksums of the index and both files stayed unchanged.

No other dependency changed in the report. The updated clone passed `go test -count=1 ./...`, `go vet ./...` and a build of `./cmd/vee`. These checks support moving on to review. They do not establish upgrade safety.

This trial covers local comparison for [issue #92](https://github.com/gkzz/vee/issues/92). We did not query OSV, run a pre-commit review or measure developer effort. [Issue #83](https://github.com/gkzz/vee/issues/83) tracks that separate trial.
