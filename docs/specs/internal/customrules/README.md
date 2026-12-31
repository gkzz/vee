# Custom manager validation

[Discussion #374](https://github.com/gkzz/vee/discussions/374#discussioncomment-20916893) approved the [custom manager configuration fields](../../custom-managers.md#configuration).

Each phase checks custom manager configurations in array order and stops at its first error.

1. The [settings parser](../../../../internal/cli/settings.go) checks the JSON structure of every custom manager configuration, including required fields and value types.
2. Once all configurations pass the structure checks, [custom manager validation](../../../../internal/customrules/rules.go) checks unique nonempty manager names, Go regular expressions and exactly one named `version` group in each content pattern.

For example, a missing field in `customManagers[1]` takes precedence over an invalid regular expression in `customManagers[0].matchPattern`. Keep configuration values and regex compiler output private.

The caller checks file size. Validation reads no candidate files. Capture values and scan budgets belong to extraction. See the [custom manager validation tests](../../../../internal/customrules/rules_test.go).
