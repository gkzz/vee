# Reviewing a staged x/mod update with Secretlint and vee

On 2026-12-17 an agent ran the technical checks for [issue #83](https://github.com/gkzz/vee/issues/83). Git blocked the first commit. After explicit approval for both public versions, vee found no new advisory and Git recorded exactly the staged tree.

## Setup

The agent ran `go install ./cmd/vee` with a temporary `GOBIN` before staging any changes. The binary reported [834f07d](https://github.com/gkzz/vee/commit/834f07d1ca7757f49ca207e3b3762868ddbbb6cc) and a clean tree. The trial used Go 1.27.5 and Git 2.56.1 on Linux amd64.

In a disposable clone at that revision, the agent ran `go mod edit -require=golang.org/x/mod@v0.44.0`, then `go mod tidy` with cached modules. Only `go.mod` and `go.sum` were staged. The previous version was `v0.43.0`.

For each commit attempt, Git used a temporary hook directory outside the clone. The hook ran the existing Secretlint check first. Secretlint passed on all three attempts. The hook then ran the installed binary and returned its exit code.

## Results

The terminal and hook used the same commands. The first command requested an online review without approving either version. The report listed both missing approvals. The second command requires consent to send the two coordinates to OSV.

```sh
vee review --staged --format json --allow-osv
vee review --staged --format json --allow-osv \
  --allow-osv-target golang.org/x/mod@v0.43.0 \
  --allow-osv-target golang.org/x/mod@v0.44.0
```

The offline checks used `vee review --staged --format json` without local evidence. After the successful commit, the agent staged a second change from v0.44.0 to v0.42.0 as a fixture. The fixture ran offline only.

| JSON report | Invocation | Decision | vee exit | Git exit | CLI wall time (ms) |
| --- | --- | --- | --- | --- | --- |
| [Terminal](installed-review/initial.json) | No approved targets | BLOCK | 3 | — | 34 |
| [Terminal](installed-review/offline.json) | Offline | BLOCK | 3 | — | 30 |
| [Terminal](installed-review/online.json) | Both targets | ALLOW | 0 | — | 429 |
| [Hook](installed-review/initial-hook.json) | No approved targets | BLOCK | 3 | 1 | 28 |
| [Hook](installed-review/online-hook.json) | Both targets | ALLOW | 0 | 0 | 442 |
| [Terminal](installed-review/fixture.json) | Offline fixture | BLOCK | 3 | — | 30 |
| [Hook](installed-review/fixture-hook.json) | Offline fixture | BLOCK | 3 | 1 | 28 |

The reports include UTC timestamps. Offline reports use `$HOME` for the local home directory. Timings cover the CLI invocation only. Each approved report shows one page per version, consistent with one batch per run. We did not trace HTTP request counts.

Both approved runs completed OSV coverage for the two versions. Missing approvals and unavailable offline evidence each led to an incomplete review. The agent made no corrections or retries after approval within either workflow.

## Snapshot and compatibility checks

The reports agree on HEAD and index within each staged change. Immediately before and after each vee invocation, HEAD, Git status and checksums of the index and both files matched. Only the successful Git commit advanced HEAD.

An independent clone at the same revision matched the reviewed tree `2dffee7679d1c40e7e3238cbaf555979408be5e5` before each check. It had no unstaged changes or untracked inputs. With `GOPROXY=off`, `go test -count=1 ./...`, `go vet ./...` and `go build -o vee ./cmd/vee` passed.

The reports still flagged gaps in Go version requirements, retractions, version metadata and release notes. The trial did not collect that upstream evidence. Passing the local checks does not establish upgrade safety.

## Remaining developer trial

Developer setup time, approval time, corrections, retries and unaided interpretation remain unmeasured. Use the [measurement procedure](../testing.md#measuring-approval-time-for-dependency-updates) for a developer-led run before drawing conclusions about usability or release readiness.
