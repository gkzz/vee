# CLI package

Both diff modes resolve [project settings](../../project-settings.md) and explicit options before comparison. [Replay](../../show.md) uses the saved report alone.

Local validation, `config show`, preview and baseline comparisons use the same [settings parser](../../../../internal/cli/settings.go). It defaults an omitted `customType` to `"regex"`, rejects non-string or repeated fields and passes the decoded entries to [custom manager validation](../custommanager/README.md#current-validation). Staged and revision comparisons extract configured custom managers in text mode. When any custom managers are configured, JSON output fails with `custom managers require text output. Run without --json.`, including for empty results. JSON v6 reporting and replay remain tracked by [#366](https://github.com/gkzz/vee/issues/366).

`cli` validates arguments, dispatches `config`, `diff` and `show`, and writes text or JSON from the [shared report](../report/README.md). It returns status 0 for a complete comparison, 1 for a failed or incomplete comparison and 2 for invalid arguments.

| Contract | Implementation | Tests |
| --- | --- | --- |
| [CLI conventions](../../cli.md) | [Dispatch](../../../../internal/cli/cli.go) and [usage output](../../../../internal/cli/args.go) | [Help, usage and option order](../../../../internal/cli/usage_test.go) |
| [Shared project settings](../../project-settings.md) | [Settings parser](../../../../internal/cli/settings.go) | [Baseline and flag parity](../../../../internal/cli/shared_config_test.go) |
| [Local settings validation, display and preview](../../project-settings.md#check-a-proposed-settings-file) | [Config command](../../../../internal/cli/config.go), [preview](../../../../internal/cli/preview.go) | [Config tests](../../../../internal/cli/config_test.go) |
| [Opt-in mise comparison](../../mise.md#minimum-required-mise-version) | [Diff options](../../../../internal/cli/diff.go) | [Both modes, saved reports and diagnostics](../../../../internal/cli/mise_min_version_test.go) |
| [Expanded mise grouping](../../mise-lock.md#root-level-grouping) | [Diff options](../../../../internal/cli/diff.go) | [Git comparisons and offline replay](../../../../internal/cli/mise_expanded_test.go) |
| [Explicit mise directories](../../mise-lock.md#explicit-directories) | [Diff options](../../../../internal/cli/diff.go) | [Selection and replay](../../../../internal/cli/mise_lock_dirs_test.go) |
| [Task tools](../../mise-task-tools.md) | [Diff options](../../../../internal/cli/diff.go) | [Task comparison and replay](../../../../internal/cli/mise_task_tools_test.go) |
| [Saved report display](../../show.md) | [Show command](../../../../internal/cli/show.go) | [Show tests](../../../../internal/cli/show_test.go) |
| [Staged comparison and shared report](../../staged-diff.md) | [Diff output](../../../../internal/cli/diff.go), [Text](../../../../internal/report/text.go), [JSON](../../../../internal/report/report.go) | [CLI tests](../../../../internal/cli/diff_test.go), [JSON tests](../../../../internal/cli/diff_json_test.go), [report transition](../../../../internal/cli/report_transition_test.go) |
| [Revision comparison](../../revision-diff.md) | [Diff command](../../../../internal/cli/diff.go) | [Revision comparison](../../../../internal/cli/revision_diff_test.go), [history cases](../../../../internal/cli/revision_history_test.go) |
| [npm declarations](../../package-json.md) | [Classification](../../../../internal/compare/report.go) | [CLI integration](../../../../internal/cli/package_json_test.go) |
| [mise declarations](../../mise.md) | [Diff output](../../../../internal/cli/diff.go), [Text](../../../../internal/report/text.go), [JSON](../../../../internal/report/report.go) | [Mise CLI tests](../../../../internal/cli/mise_test.go) |
| [Custom manager extraction](../../custom-managers.md) | [Settings and extraction](../../../../internal/cli/settings.go), [regex extraction](../../../../internal/custommanager/regex.go) | [Custom manager integration tests](../../../../internal/cli/custom_manager_test.go) |

## Command dispatch

**Approved** · [Discussion #128](https://github.com/gkzz/vee/discussions/128)

[Run](../../../../internal/cli/cli.go) handles root help and command selection. Commands own their usage text, argument parsing and error precedence. They share standalone help detection, usage output and the exit codes for those responses. See [Discussion #152](https://github.com/gkzz/vee/discussions/152#discussioncomment-20566355).

The [dispatch tests](../../../../internal/cli/usage_test.go) check both streams and exit codes across calls. Help and argument errors must not invoke Git. Each call uses only its own arguments and writers.

Follow the [CLI output and exit rules](../../cli.md#output-and-exit-status) at both levels. If writing usage to stderr fails, return 1 even though the arguments were invalid.
