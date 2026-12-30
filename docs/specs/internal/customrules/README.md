# Custom rule validation

[Discussion #374](https://github.com/gkzz/vee/discussions/374#discussioncomment-20916893) approved the [rule fields](../../custom-managers.md#configuration).

[Rule validation](../../../../internal/customrules/rules.go) checks unique nonempty names, Go regular expressions and exactly one named `version` group in each content pattern. Report the first failure in array order by index and field. Keep rule values and regex compiler output private.

The caller checks JSON structure and file size. Validation reads no candidate files. Capture values and scan budgets belong to extraction. See the [rule tests](../../../../internal/customrules/rules_test.go).
