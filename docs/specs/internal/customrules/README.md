# Custom rule validation

[Discussion #374](https://github.com/gkzz/vee/discussions/374#discussioncomment-20916893) approved the [rule fields](../../custom-managers.md#configuration).

Each phase checks rules in array order and stops at its first error.

1. The [settings parser](../../../../internal/cli/settings.go) checks the JSON structure of every rule, including required fields and value types.
2. Once all rules pass the structure checks, [rule validation](../../../../internal/customrules/rules.go) checks unique nonempty names, Go regular expressions and exactly one named `version` group in each content pattern.

For example, a missing field in `customManagers[1]` takes precedence over an invalid regular expression in `customManagers[0].matchPattern`. Keep rule values and regex compiler output private.

The caller checks file size. Validation reads no candidate files. Capture values and scan budgets belong to extraction. See the [rule tests](../../../../internal/customrules/rules_test.go).

## File selection

The [file matcher](../../../../internal/customrules/rules.go) applies the approved [whole-path rule](../../custom-managers.md#configuration) to a repository-relative Git path. A matching prefix or suffix alone cannot select the file. If one alternative matches a prefix and another matches the full path, select the file.

[Selection tests](../../../../internal/customrules/rules_test.go) exercise these cases without reading repository files. Snapshot integration and version extraction remain separate work.
