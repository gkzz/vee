# Custom report compatibility

This page tracks when custom manager reports can be written and replayed by the CLI and GitHub Action. The public JSON v6 switch remains behind a release boundary. Candidate support does not change the current JSON output or replay behavior.

## Compatibility table

| Capability | CLI | GitHub Action | First supported release or pinned revision |
| --- | --- | --- | --- |
| Custom manager comparison in text output | Available in the current source tree | Not available through Action JSON reports | Not applicable |
| Custom manager scope and results in candidate JSON v6 | Not available at revision `993712199c4b1a2d0dd3088135a5c8e84217fd03` | Not available at revision `993712199c4b1a2d0dd3088135a5c8e84217fd03` | Not announced |
| Replay of earlier candidate v6 reports | Supported for the candidate report fields implemented by the reader | Supported through the Action's candidate replay path | Candidate revision only, not a released compatibility promise |
| Replay of extended candidate v6 reports by older readers | Older readers reject unsupported custom scope or results before producing output | Depends on the CLI reader used by the pinned Action revision | Not announced |

The revision above is the `main` commit verified with #416. Its CLI tests confirm that candidate v6 reports with unsupported custom scope or results are rejected for file and standard input replay without partial output. The custom report extension is still pending, so no CLI release or Action pin is listed as supporting it.

## Updating this table

Before enabling extended JSON output, replace “Not announced” only after verification identifies the first supporting CLI release and Action version or pinned revision. Test direct JSON and replay with both file and standard input. Confirm that an older reader rejects an extended report before writing output. Record the exact release or full commit SHA and link the verification PR or workflow run.

After each release, update the table with the oldest supported CLI release and Action pin. Keep candidate revisions, released versions and unverified claims clearly distinguished. Do not infer Action support from formatter unit tests alone. Verify the actual Action run, logs and job summary.

For the report contract and release boundary, see [effective comparison scope and JSON v6](../specs/report-scope-v6.md). For current output formats, see [command outputs](outputs.md) and the [GitHub Action guide](github-actions.md).
