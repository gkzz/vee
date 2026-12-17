# GitHub package

`github` validates the supplied [repository identifier](../../githubrepo/README.md) and returns metadata when the response confirms the requested public repository. The caller authorizes the lookup and selects the authentication mode. The [GitHub lookup contract](../../../network-policy.md#github-repository-lookup) defines authorization, transport, and failure behavior. The [release notes contract](../../../release-notes.md) defines bounded anonymous release-list requests and their coverage.

The adapter decodes GitHub responses into private types and returns validated observations. The [release evidence file](../../../release-notes.md) stores the fields of each published release using the schema 1 JSON names.

| Responsibility | Implementation | Tests |
| --- | --- | --- |
| Check repository identity and visibility | [Repository lookup](../../../../../internal/adapter/github/repository.go) | [Public metadata and rejected responses](../../../../../internal/adapter/github/repository_test.go) |
| List bounded public releases after repository verification | [Release listing](../../../../../internal/adapter/github/releases.go) | [Pagination, coverage, and validation](../../../../../internal/adapter/github/releases_test.go) |
| Bound requests and report failures | [HTTP client](../../../../../internal/adapter/github/client.go), [error classification](../../../../../internal/adapter/github/errors.go) | [Transport and errors](../../../../../internal/adapter/github/client_test.go) |
| Find trusted `gh` and manage credentials in authenticated mode | [Executable lookup](../../../../../internal/adapter/github/gh_path.go), [authentication](../../../../../internal/adapter/github/auth.go) | [Executable path](../../../../../internal/adapter/github/gh_path_test.go), [credential lookup](../../../../../internal/adapter/github/auth_test.go), [credential refresh](../../../../../internal/adapter/github/auth_refresh_test.go), [Unix cancellation](../../../../../internal/adapter/github/auth_cancel_unix_test.go) |

See the [verification instructions](../../../network-policy.md#verify-the-github-client) for the opt-in live lookup. The default tests use fixtures and a fake `gh` process.
