# Package specifications

Package specifications link responsibilities to implementation and tests. Product behavior shared across packages is described in the [comparison specifications](../README.md).

| Package | Responsibility |
| --- | --- |
| [`actionrun`](../../../internal/actionrun) | [Dependency review execution](actionrun/README.md) |
| [`adapter/github`](../../../internal/adapter/github) | [GitHub Actions](adapter/github/README.md) |
| [`cli`](../../../internal/cli) | [Arguments and output](cli/README.md) |
| [`compare`](../../../internal/compare) | [Change classification and report construction](compare/README.md) |
| [`custommanager`](../../../internal/custommanager) | [Custom manager validation](custommanager/README.md#current-validation) and [planned extraction](custommanager/README.md#planned-responsibilities) |
| [`dockerrefs`](../../../internal/dockerrefs) | [Dockerfile base images](dockerrefs/README.md) |
| [`manager`](../../../internal/manager) | [Check selection and evaluation](manager/README.md) |
| [`report`](../../../internal/report) | [Report model and output](report/README.md) |
| [`workflowrefs`](../../../internal/workflowrefs) | [Workflow reference comparison](workflowrefs/README.md) |
| [`staged`](../../../internal/staged) | [Git snapshots and revalidation](staged/README.md) |
| [`diff`](../../../internal/diff) | [Manifest correspondence and dependency comparison](diff/README.md) |

The executable entry point is [`cmd/vee`](../../../cmd/vee/main.go). Tests are kept beside the implementation.

## Package dependencies

The [dependency test](../../../internal/dependencies_test.go) checks direct and transitive imports against [ADR 0015](../../development/adr/0015-go-package-layout.md). It excludes test imports.

- `actionrun`, `diff`, `compare` and `report` must stay independent of service adapters.
- `report` must stay independent of all sibling packages under `internal/`.
- `diff` must stay independent of `report` and `staged`. It returns declaration changes and issues in `diff.Result`.
- `compare` can use `diff` and `report`. It must stay independent of `staged` so it can build reports without Git.

Run `go test -count=1 ./internal` from the repository root to check these boundaries.

The test uses the build configuration of the `go list` subprocess. Passing `-tags` directly to `go test` does not pass those tags to `go list`. Set `GOFLAGS` to apply the same tags to both commands.

```sh
GOFLAGS="-tags=integration" go test -count=1 ./internal
```
