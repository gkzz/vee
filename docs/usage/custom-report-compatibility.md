# Custom report compatibility

This page tracks when custom manager reports can be written and replayed by the CLI and GitHub Action. The public JSON v6 switch remains behind a release boundary. Candidate support does not change the current JSON output or replay behavior.

## Compatibility table

| Capability | CLI status | GitHub Action status | First supported CLI release or revision | First supported Action version or revision |
| --- | --- | --- | --- | --- |
| Custom manager comparison in text output | Available in the current source tree | Not available through Action JSON reports | Not applicable | Not applicable |
| Custom JSON v6 through the candidate CLI | [13-case candidate verification](https://github.com/gkzz/vee/actions/runs/53218452025) at test revision [`4e3263443fbd057edb8a1b267af6c217d2d30c24`](https://github.com/gkzz/vee/commit/4e3263443fbd057edb8a1b267af6c217d2d30c24) passed with candidate test binaries. | Not applicable | Not announced | Not applicable |
| Custom JSON v6 through the hosted candidate Action | Not applicable | The [13-case hosted workflow](https://github.com/gkzz/vee/actions/runs/53218452025) passed at test revision [`4e3263443fbd057edb8a1b267af6c217d2d30c24`](https://github.com/gkzz/vee/commit/4e3263443fbd057edb8a1b267af6c217d2d30c24). Its Candidate Action jobs exercised test binaries and checked Action outcomes, outputs, logs and job summaries. | Not applicable | Not announced |
| Rejection of unsupported custom v6 reports by the reader | At [revision `993712199c4b1a2d0dd3088135a5c8e84217fd03`](https://github.com/gkzz/vee/commit/993712199c4b1a2d0dd3088135a5c8e84217fd03), file and stdin tests rejected custom scope and `customChanges`, including `customChanges: []`, before output | Rejection by this Action revision was not tested | Not applicable | Not applicable |

The [rejection tests in PR #416](https://github.com/gkzz/vee/pull/416) ran at the revision shown above ([workflow run](https://github.com/gkzz/vee/actions/runs/53161565266)). The result applies only to that revision and the cases in `TestShowV6RejectsUnsupportedCustomChanges`. The [candidate verification record](https://github.com/gkzz/vee/issues/366#issuecomment-8292739345) lists the tested combinations and their limits.

The newer [candidate verification workflow](https://github.com/gkzz/vee/actions/runs/53218452025) passed all 13 Candidate Action scenarios at test revision [`4e3263443fbd057edb8a1b267af6c217d2d30c24`](https://github.com/gkzz/vee/commit/4e3263443fbd057edb8a1b267af6c217d2d30c24), including empty, custom, mixed, overlapping, match-loss, incomplete, unsupported and unavailable-data cases. The hosted Action used candidate test binaries. This verifies candidate behavior and does not announce public CLI or Action support.

## Updating this table

Before enabling extended JSON output, replace “Not announced” only after verification identifies the first supporting CLI release and Action version or pinned revision. Test direct JSON and replay with both file and standard input. Confirm that a specifically identified older reader rejects an extended report before writing output. Record the exact release or full commit SHA and link the verification PR or workflow run.

After each release, update both first-support columns together when CLI and Action support ship together. Keep candidate revisions, released versions and unverified claims clearly distinguished. Candidate test binaries do not establish public Action support. Verify the hosted Action run, logs and job summary before updating its column.

For the report contract and release boundary, see [effective comparison scope and JSON v6](../specs/report-scope-v6.md). For current output formats, see [command outputs](outputs.md) and the [GitHub Action guide](github-actions.md).
