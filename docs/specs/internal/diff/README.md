# Diff package

[Opt-in mise lock comparison](../../mise-lock.md) — Match requested and locked versions by tool key, specifier, options and backend.

`diff` matches captured manifests and compares Go, npm and mise declarations. The zero value of `diff.Options` compares mise tools alone for mise files. Set `MiseMinVersion` to include the [minimum required version](../../mise.md#minimum-required-mise-version). Set `MiseTaskTools` to compare [task requests](../../mise-task-tools.md) independently of top-level tools. All modes return a `diff.Result`. It uses local input supplied by [`staged`](../staged/README.md) and does not call Git or external services.

| Contract | Implementation | Tests |
| --- | --- | --- |
| [Requirement comparison](../../staged-diff.md#acceptance-criteria) | [Changes](../../../../internal/diff/changes.go) | [Change cases](../../../../internal/diff/changes_test.go) |
| [Manifest correspondence and diagnostics](../../git-snapshot.md#manifest-correspondence) | [Manifest matching](../../../../internal/diff/manifests.go) | [Manifest cases](../../../../internal/diff/manifests_test.go), [CLI move tests](../../../../internal/cli/manifest_test.go), [diagnostics](../../../../internal/cli/manifest_diagnostics_test.go) |
| [Committed revision comparison](../../revision-diff.md) | [Shared comparison](../../../../internal/diff/changes.go) | [Garage UI fixture](../../../../internal/cli/garage_ui_test.go) |
| [npm declarations](../../package-json.md) | [Implementation](../../../../internal/diff/package_json.go) | [CLI integration](../../../../internal/cli/package_json_test.go) |
| [mise declarations](../../mise.md) | [TOML extraction and comparison](../../../../internal/diff/mise.go) | [Mise cases](../../../../internal/diff/mise_test.go), [CLI integration](../../../../internal/cli/mise_test.go) |
