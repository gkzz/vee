# Custom report compatibility

This page tracks when custom manager reports can be written and replayed by the CLI and GitHub Action. The public JSON v6 switch remains behind a release boundary. Candidate support does not change the current JSON output or replay behavior.

## Compatibility table

| Capability | CLI status | GitHub Action status | First supported CLI release or revision | First supported Action version or revision |
| --- | --- | --- | --- | --- |
| Custom manager comparison in text output | Available in the current source tree | Not available through Action JSON reports | Not applicable | Not applicable |
| Custom JSON v6 through the candidate CLI | [CLI tests](https://github.com/gkzz/vee/actions/runs/53210771023) at `3a6b898530b66c72e68d097cdaeb7876528a57d2` compared staged and revision output with file and stdin replay. | Not applicable | Not announced | Not applicable |
| Custom JSON v6 through the candidate Action | Not applicable | [Runner tests](https://github.com/gkzz/vee/pull/421) cover logs and summaries. A [composite Action run](https://github.com/gkzz/vee/actions/runs/53210873553/job/164779173932) at `1886d59cf59a4a75623addc8c9e852fd44006cc0` verified mixed results using test binaries. | Not applicable | Not applicable | Not announced |
| Rejection of unsupported custom v6 reports by the reader | At [revision `993712199c4b1a2d0dd3088135a5c8e84217fd03`](https://github.com/gkzz/vee/commit/993712199c4b1a2d0dd3088135a5c8e84217fd03), file and stdin tests rejected custom scope and `customChanges`, including `customChanges: []`, before output | Rejection by this Action revision was not tested | Not applicable | Not applicable |

The [rejection tests in PR #416](https://github.com/gkzz/vee/pull/416) ran at the revision shown above ([workflow run](https://github.com/gkzz/vee/actions/runs/53161565266)). The result applies only to that revision and the cases in `TestShowV6RejectsUnsupportedCustomChanges`. The [candidate verification record](https://github.com/gkzz/vee/issues/366#issuecomment-8292739345) lists the tested combinations and their limits. Public custom JSON support remains unannounced.

## Updating this table

Before enabling extended JSON output, replace “Not announced” only after verification identifies the first supporting CLI release and Action version or pinned revision. Test direct JSON and replay with both file and standard input. Confirm that a specifically identified older reader rejects an extended report before writing output. Record the exact release or full commit SHA and link the verification PR or workflow run.

After each release, update both first-support columns together when CLI and Action support ship together. Keep candidate revisions, released versions and unverified claims clearly distinguished. Internal runner tests do not establish actual Action workflow support. Verify the Action run, logs and job summary before updating its column.

For the report contract and release boundary, see [effective comparison scope and JSON v6](../specs/report-scope-v6.md). For current output formats, see [command outputs](outputs.md) and the [GitHub Action guide](github-actions.md).
