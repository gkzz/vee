# CLI package

`cli` validates arguments, dispatches the supported diff command and writes text or JSON from the [shared report](../report/README.md). It returns status 0 for a complete comparison, 1 for a failed or incomplete comparison and 2 for invalid arguments.

| Contract | Implementation | Tests |
| --- | --- | --- |
| [Staged comparison and shared report](../../staged-diff.md) | [Diff output](../../../../internal/cli/diff.go), [Text](../../../../internal/report/text.go), [JSON](../../../../internal/report/report.go) | [CLI tests](../../../../internal/cli/diff_test.go), [JSON tests](../../../../internal/cli/diff_json_test.go), [report transition](../../../../internal/cli/report_transition_test.go) |
| [Revision comparison](../../revision-diff.md) | [Diff command](../../../../internal/cli/diff.go) | [Revision comparison](../../../../internal/cli/revision_diff_test.go), [history cases](../../../../internal/cli/revision_history_test.go) |
| [npm declarations](../../package-json.md) | [Classification](../../../../internal/compare/report.go) | [CLI integration](../../../../internal/cli/package_json_test.go) |
| [mise declarations](../../mise.md) | [Diff output](../../../../internal/cli/diff.go), [Text](../../../../internal/report/text.go), [JSON](../../../../internal/report/report.go) | [Mise CLI tests](../../../../internal/cli/mise_test.go) |

## Command dispatch

**Approved** · [Discussion #128](https://github.com/gkzz/vee/discussions/128)

[Run](../../../../internal/cli/cli.go) handles root help and command selection. Commands own their usage text, argument parsing and exit codes. They share the code that writes help and usage.

The [dispatch tests](../../../../internal/cli/usage_test.go) check both streams and exit codes across calls. Help and argument errors must not invoke Git. Each call uses only its own arguments and writers.

At the root and under `diff`, accept `-h` or `--help` alone. Both levels use the same usage text.

| Request | stdout | stderr | Exit |
| --- | --- | --- | --- |
| Help | Usage once | Empty | 0 |
| Invalid arguments | Empty | Usage once | 2 |

A failed help write returns 1. Invalid arguments still return 2 if writing usage fails. See the [shared diff contract](../../staged-diff.md#output-and-exit-status) for report output.
