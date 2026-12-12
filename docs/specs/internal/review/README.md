# Review package

`review` evaluates [staged declarations](../staged/README.md) against [local evidence](../evidence/README.md). After evaluation it revalidates the snapshot and returns the report and policy status. The CLI can render the report in text or JSON. Supporting checks are advisory.

If the initial read of a staged manifest fails, the CLI writes a diagnostic to standard error, leaves standard output empty, and exits with status 1.

| Contract | Implementation | Tests |
| --- | --- | --- |
| [Offline review, policy, and output](../../offline-vuln.md#implementation-and-tests) | [Evaluation flow](../../../../internal/review/review.go), [report rendering](../../../../internal/review/report.go) | [Review status and output](../../../../internal/cli/cli_test.go), [invalid staged manifest](../../../../internal/cli/manifest_diagnostics_test.go), [snapshot revalidation](../../../../internal/cli/git_test.go) |
| [Vulnerability comparison and advisory identity](../../offline-vuln.md#advisory-identity) | [Advisory comparison and alternative selection](../../../../internal/review/vulnerabilities.go) | [Alias comparison](../../../../internal/review/vulnerabilities_test.go), [policy and suggestions](../../../../internal/cli/cli_test.go) |
| [Go directive comparison](../../go-requirements.md#review-and-acceptance) | [Go requirements check](../../../../internal/review/go_requirements.go) | [Version ordering](../../../../internal/review/go_requirements_test.go), [Go requirements reports](../../../../internal/cli/go_requirements_test.go) |
| [Version classification and age](../../version-metadata.md) | [Version metadata check](../../../../internal/review/version_metadata.go) | [Version classification](../../../../internal/review/version_metadata_test.go), [Version metadata reports](../../../../internal/cli/version_metadata_test.go) |
| [Retraction matching and freshness](../../retraction.md#offline-review) | [Retraction check](../../../../internal/review/retraction.go) | [Matching and rationale](../../../../internal/review/retraction_test.go), [Retraction reports](../../../../internal/cli/retraction_test.go) |
