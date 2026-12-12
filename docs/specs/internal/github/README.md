# GitHub package

`github` validates the supplied [repository identifier](../githubrepo/README.md) and returns metadata when the response confirms the requested public repository. The caller authorizes the lookup and selects the authentication mode. The [GitHub lookup contract](../../network-policy.md#github-repository-lookup) defines authorization, transport, and failure behavior.

| Responsibility | Implementation | Tests |
| --- | --- | --- |
| Check repository identity and visibility | [Repository lookup](../../../../internal/github/repository.go) | [Public metadata and rejected responses](../../../../internal/github/repository_test.go) |
| Bound requests and report failures | [HTTP client](../../../../internal/github/client.go), [error classification](../../../../internal/github/errors.go) | [Transport and errors](../../../../internal/github/client_test.go) |
| Find trusted `gh` and manage credentials in authenticated mode | [Executable lookup](../../../../internal/github/gh_path.go), [authentication](../../../../internal/github/auth.go) | [Executable path](../../../../internal/github/gh_path_test.go), [credential lookup](../../../../internal/github/auth_test.go), [credential refresh](../../../../internal/github/auth_refresh_test.go), [Unix cancellation](../../../../internal/github/auth_cancel_unix_test.go) |

See the [verification instructions](../../network-policy.md#verify-the-github-client) for the opt-in live lookup. The default tests use fixtures and a fake `gh` process.
