# Package specifications

For code in `internal/<package>/`, start at `docs/specs/internal/<package>/README.md`. Each page states the package boundary and links to the contracts, implementation, and tests. The [product specifications](../README.md) own behavior that spans packages, including staged review, exit status, and network policy.

| Package | Specification |
| --- | --- |
| [`cli`](../../../internal/cli) | [Command dispatch and evidence acquisition](cli/README.md) |
| [`evidence`](../../../internal/evidence) | [Local evidence and installation](evidence/README.md) |
| [`review`](../../../internal/review) | [Offline evaluation and reporting](review/README.md) |
| [`staged`](../../../internal/staged) | [Git snapshots and revalidation](staged/README.md) |
| [`diff`](../../../internal/diff) | [Local declaration comparison](diff/README.md) |
| [`adapter/github`](../../../internal/adapter/github) | [GitHub repository metadata client](adapter/github/README.md) |
| [`githubrepo`](../../../internal/githubrepo) | [GitHub repository identifiers](githubrepo/README.md) |
| [`adapter/osv`](../../../internal/adapter/osv) | [OSV API client](adapter/osv/README.md) |

[`internal/testutil`](../../../internal/testutil/fakegh.go) supplies the fake `gh` process for the [GitHub client tests](adapter/github/README.md). See the [testing strategy](../../testing.md#verification-levels) for the scope of adapter checks.
