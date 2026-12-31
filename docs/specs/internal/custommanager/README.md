# Custom manager validation and extraction

## Current validation

[Discussion #374](https://github.com/gkzz/vee/discussions/374#discussioncomment-20916893) approved the [custom manager configuration fields](../../custom-managers.md#configuration).

Each phase checks custom manager configurations in array order and stops at its first error.

1. The [settings parser](../../../../internal/cli/settings.go) checks the JSON structure of every custom manager configuration, including required fields and value types.
2. Once all configurations pass the structure checks, [custom manager validation](../../../../internal/custommanager/validation.go) checks unique nonempty manager names and the extraction type. Only `"regex"` is valid. Both patterns must compile as Go regular expressions. Each content pattern must have exactly one named `version` group.

## File selection

The [file matcher](../../../../internal/custommanager/validation.go) applies the approved [whole-path rule](../../custom-managers.md#configuration) to a repository-relative Git path. A matching prefix or suffix alone cannot select the file. If one alternative matches a prefix and another matches the full path, select the file.

[Selection tests](../../../../internal/custommanager/validation_test.go) exercise these cases without reading repository files.

## Validation order

[Discussion #385](https://github.com/gkzz/vee/discussions/385#discussioncomment-20930918) requires the same validation for implicit and explicit regex managers. The parser supplies the default only when `customType` is absent. Duplicate names fail even when only one entry specifies the type.

For example, a missing field in `customManagers[1]` takes precedence over an invalid regular expression in `customManagers[0].matchPattern`. Keep configuration values and regex compiler output private.

The caller checks file size. Validation reads no candidate files. Capture values and scan budgets belong to extraction. See the [custom manager validation tests](../../../../internal/custommanager/validation_test.go).

## Extraction

[`regex.go`](../../../../internal/custommanager/regex.go) extracts version observations from file contents selected by the caller. It reuses the same type-specific validation as local configuration checks and follows the [per-manager match threshold](../../custom-managers.md#match-threshold). Keep Git access and CLI handling in the callers so [preview](https://github.com/gkzz/vee/issues/365) can reuse extraction.

## Package layout

The implementation uses one package, `internal/custommanager`, while regex is the only supported type.

| File | Responsibility |
| --- | --- |
| `config.go` | Custom manager configuration and shared types |
| `validation.go` | Common checks, `CompileFileMatcher` and dispatch by `customType` |
| `regex.go` | Regex validation and version extraction |

CLI behavior is covered by [custom manager integration tests](../../../../internal/cli/custom_manager_test.go). Custom managers require text output. JSON v6 reporting and replay remain tracked by [#366](https://github.com/gkzz/vee/issues/366).
