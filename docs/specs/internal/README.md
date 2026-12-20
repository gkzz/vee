# Package specifications

Package specifications link responsibilities to implementation and tests. Product behavior shared across packages is described in the [comparison specifications](../README.md).

| Package | Responsibility |
| --- | --- |
| [`cli`](../../../internal/cli) | [Arguments and output](cli/README.md) |
| [`compare`](../../../internal/compare) | [Change classification and report construction](compare/README.md) |
| [`report`](../../../internal/report) | [Report model and output](report/README.md) |
| [`staged`](../../../internal/staged) | [Git snapshots and revalidation](staged/README.md) |
| [`diff`](../../../internal/diff) | [Manifest correspondence and dependency comparison](diff/README.md) |

The executable entry point is [`cmd/vee`](../../../cmd/vee/main.go). Tests are kept beside the implementation.
