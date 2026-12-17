# GitHub repository identifier package

`githubrepo` parses identifiers of the form `owner/repo` and preserves their spelling. It accepts nonempty components with ASCII letters, digits, hyphens, and underscores. The repository name also accepts periods, except for the names `.` and `..`, and allows at most 100 characters. Invalid input returns `ErrInvalidRepository`.

[Identifier parsing and validation](../../../../internal/githubrepo/repository.go) and its [unit tests](../../../../internal/githubrepo/repository_test.go) define the supported local syntax. The [GitHub lookup contract](../../network-policy.md#github-repository-lookup) requires validation before credential lookup or HTTP. The [client tests](../../../../internal/adapter/github/repository_test.go) cover that boundary.
