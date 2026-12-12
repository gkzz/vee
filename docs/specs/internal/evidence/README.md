# Evidence package

`evidence` validates local records and exposes observations for offline review. Lookups for vulnerabilities, upstream Go directives, and version metadata use exact module and version coordinates. Retraction observations use the module path and carry the recorded version list and selected source. Release observations keep module mappings separate from repository listings and page coverage. Repository acquisition validates before persistence. Local release evidence is validated strictly when read. The package installs validated evidence with atomic file replacement. See the [release notes contract](../../release-notes.md) for schema and validation rules.

| Contract | Implementation | Tests |
| --- | --- | --- |
| [Vulnerability snapshot format](../../offline-vuln.md#evidence-format) and [sync recovery](../../offline-vuln.md#sync-recovery) | [Decoding and freshness](../../../../internal/evidence/evidence.go), [installation](../../../../internal/evidence/install.go) | [Sync and review integration](../../../../internal/cli/cli_test.go) |
| [Go requirement records](../../go-requirements.md#local-input) | [Manifest validation and storage](../../../../internal/evidence/go_requirements.go) | [Go requirement validation](../../../../internal/evidence/go_requirements_test.go) |
| [Version metadata records](../../version-metadata.md#local-input-and-evaluation-time) | [Metadata decoding and storage](../../../../internal/evidence/version_metadata.go) | [Version metadata validation](../../../../internal/evidence/version_metadata_test.go) |
| [Retraction records](../../retraction.md#local-evidence) | [Source selection, validation, and storage](../../../../internal/evidence/retraction.go) | [Retraction evidence validation](../../../../internal/evidence/retraction_test.go) |
| [Release mappings and observations](../../release-notes.md#acquisition-and-coverage) | [Mapping, schema validation, and storage](../../../../internal/evidence/release.go) | [Release mapping and evidence validation](../../../../internal/evidence/release_test.go) |
