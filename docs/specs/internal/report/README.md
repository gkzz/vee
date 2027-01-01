# Report package

The [report model and JSON encoder](../../../../internal/report/report.go) and [text renderer](../../../../internal/report/text.go) follow the [shared output contract](../../staged-diff.md). They use the classifications and completeness supplied by [the comparison core](../compare/README.md). They need no Git checkout.

The [CLI](../cli/README.md) checks the report encoding before output. For an incomplete comparison, text output marks the comparison incomplete and the CLI writes diagnostics to standard error. Custom manager possible match loss is also shown beside the affected custom finding, including when replay renders the report. Match the structured reason, manager name and path independently of the diagnostic wording. The text renderer includes only that warning and does not expose diagnostic details. [JSON output](../../staged-diff.md#json-output) includes diagnostics in the report.

See the [incomplete report test](../../../../internal/report/report_test.go) and [CLI encoding and output tests](../../../../internal/cli/diff_json_test.go).

The [internal v6 reader](../../../../internal/report/v6.go) validates the [v6 contract](../../show.md#json-v6-replay) before rendering. The [replay tests](../../../../internal/cli/show_v6_reader_test.go) exercise files and standard input. The [internal writer](../../../../internal/report/write_v6.go) checks the complete document with the reader before returning any bytes. The [round-trip tests](../../../../internal/report/write_v6_test.go) compare JSON fields and replay text.

Public replay and output switch to v6 in the same release after the [migration checks](../../report-scope-v6.md#migration-checks).

The current [JSON v1 through v5 reader](../../../../internal/report/read.go) checks the [saved report contract](../../show.md#validation) and [v5 scope](../../mise-task-tools.md#json-v5) before returning a report for display. See the [reader tests](../../../../internal/report/read_test.go) and [pair checks](../../../../internal/report/mise_pairs_test.go).

`DeclarationTypes` lists the manager and declaration type pairs that a schema version supports. Only v5 includes `mise/taskTools`.

## Package dependencies

[ADR 0015](../../../development/adr/0015-go-package-layout.md) keeps the report independent of the CLI, comparison code and optional features. The [dependency test](../../../../internal/dependencies_test.go) checks the production import graph using the [build configuration of `go list`](../README.md#package-dependencies). It rejects direct and indirect imports of sibling packages under `internal/`, including future consumers. Test imports do not count.
