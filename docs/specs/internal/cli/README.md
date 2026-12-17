# CLI package

`cli` receives the command arguments and output streams from the [executable](../../../../cmd/vee/main.go). It checks invocation, dispatches commands and returns the exit status. Review evaluation belongs to [`review`](../review/README.md). The explicit evidence commands collect authorized provider responses and hand records to [`evidence`](../evidence/README.md) for validation and storage. Release acquisition validates each repository observation before writing and preserves valid observations for other repositories when one result is invalid. The [release notes contract](../../release-notes.md) defines mapping, authorization, acquisition and offline review behavior.

| Contract | Implementation | Tests |
| --- | --- | --- |
| [Revision comparison](../../revision-diff.md) | [Compare revisions](../../../../internal/cli/diff.go) | [Revision diff](../../../../internal/cli/revision_diff_test.go), [history failures](../../../../internal/cli/revision_history_test.go) |
| [Staged comparison](../../staged-diff.md) | [Terminal diff](../../../../internal/cli/diff.go), [JSON report](../../../../internal/cli/diff_json.go) | [Staged diff](../../../../internal/cli/diff_test.go) |
| [Authorize an online OSV review](../../online-osv.md#plan-and-authorize) | [Review dispatch](../../../../internal/cli/cli.go) | [CLI online review](../../../../internal/cli/cli_test.go) |
| [Pre-commit integration](../../cli.md#pre-commit-integration) | [Review dispatch](../../../../internal/cli/cli.go) | [Git commit outcomes and retry](../../../../internal/cli/pre_commit_test.go) |
| [Staged review and sync commands](../../offline-vuln.md) | [Dispatch](../../../../internal/cli/cli.go) | [CLI integration](../../../../internal/cli/cli_test.go) |
| [Review failure diagnostics and exit status](../../offline-vuln.md#review-failures) | [Review command](../../../../internal/cli/cli.go) | [Invalid staged manifest](../../../../internal/cli/manifest_diagnostics_test.go) |
| [Shared acquisition rules and Go requirements](../../go-requirements.md#acquisition-and-acceptance) | [Shared acquisition](../../../../internal/cli/acquisition.go), [Go requirements acquisition](../../../../internal/cli/go_acquisition.go) | [Go acquisition](../../../../internal/cli/go_acquisition_test.go) |
| [Version metadata acquisition](../../version-metadata.md#acquisition) | [Version acquisition](../../../../internal/cli/version_acquisition.go) | [Version acquisition and review](../../../../internal/cli/version_metadata_test.go) |
| [Retraction acquisition](../../retraction.md) | [Retraction acquisition](../../../../internal/cli/retraction_acquisition.go) | [Retraction acquisition and review](../../../../internal/cli/retraction_test.go) |
| [Release notes acquisition](../../release-notes.md#acquisition-and-coverage) | [Release acquisition](../../../../internal/cli/release_acquisition.go) | [Offline review, authorization, coverage, and snapshot checks](../../../../internal/cli/release_acquisition_test.go) |
