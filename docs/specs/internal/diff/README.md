# Diff package

The [dry run](../../project-settings.md#check-the-shared-plan-and-local-settings) uses the same path selection and lock pairing as comparison. A lockfile change can select an unchanged configuration for built-in checks. Custom managers only scan changed paths. See the [CLI tests](../../../../internal/cli/dry_run_test.go).

[Manager factory](../manager/README.md) — Prepare the checks once from effective settings. Changes to the input or result directory list must not alter the plan’s mise lock selection. Use their selection for Git snapshots and their evaluation for comparison. Keep `go.work` and selected mise locks as supporting inputs. Run all overlapping checks and collect their findings and diagnostics independently. See the [plan tests](../../../../internal/diff/plan_test.go).

[Opt-in mise lock comparison](../../mise-lock.md) — Match requested and locked versions by tool key, specifier, options and backend.

`diff` matches captured manifests and compares Go, npm and mise declarations. The zero value of `diff.Options` compares mise tools alone for mise files. Set `MiseMinVersion` to include the [minimum required version](../../mise.md#minimum-required-mise-version). Set `MiseTaskTools` to compare [task requests](../../mise-task-tools.md) independently of top-level tools. All modes return a `diff.Result`. It uses local input supplied by [`staged`](../staged/README.md) and does not call Git or external services.

| Contract | Implementation | Tests |
| --- | --- | --- |
| [Requirement comparison](../../staged-diff.md#acceptance-criteria) | [Changes](../../../../internal/diff/changes.go) | [Change cases](../../../../internal/diff/changes_test.go) |
| [Manifest correspondence and diagnostics](../../git-snapshot.md#manifest-correspondence) | [Manifest matching](../../../../internal/diff/manifests.go) | [Manifest cases](../../../../internal/diff/manifests_test.go), [CLI move tests](../../../../internal/cli/manifest_test.go), [diagnostics](../../../../internal/cli/manifest_diagnostics_test.go) |
| [Committed revision comparison](../../revision-diff.md) | [Shared comparison](../../../../internal/diff/changes.go) | [Garage UI fixture](../../../../internal/cli/garage_ui_test.go) |
| [npm declarations](../../package-json.md) | [Implementation](../../../../internal/diff/package_json.go) | [CLI integration](../../../../internal/cli/package_json_test.go) |
| [mise declarations](../../mise.md) | [TOML extraction and comparison](../../../../internal/diff/mise.go) | [Mise cases](../../../../internal/diff/mise_test.go), [CLI integration](../../../../internal/cli/mise_test.go) |

## Effective scope and task diagnostics

The comparison result records the effective `min_version` and task tool checks independently. For unsupported task tools, the diagnostic carries the task key and, for a single request, the tool name. The [snapshot tests](../../../../internal/cli/diff_v6_test.go) check both Git modes with baseline project settings.

## Reference checks

The [v6 comparison path](../../../../internal/diff/plan.go) selects [base images](../../dockerfile.md) and [workflow steps](../../workflow-actions.md) independently. Both checks use captured Git blobs and preserve confirmed changes alongside diagnostics. [Snapshot tests](../../../../internal/cli/references_test.go) exercise the candidate flags and offline replay before the public switch.
