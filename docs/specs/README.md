# vee specifications

- [Offline vulnerability slice](offline-vuln.md) defines the implemented staged review and evidence import. The [Go requirements contract](go-requirements.md) defines the implemented supporting check. The [version metadata contract](version-metadata.md) defines version classification and exact-version Proxy metadata acquisition and review. The [retraction evidence contract](retraction.md) defines module-level version discovery, evidence validation and offline evaluation. The remaining documents describe the proposed broader MVP.

- [MVP](mvp.md) defines the scope, supported workspace semantics, and acceptance fixtures.
- [CLI](cli.md) defines output, default policy and exit status. It also covers hook integration and recovery.
- [Git snapshot](git-snapshot.md) defines staged input capture, manifest correspondence, and snapshot revalidation.
- [Evidence](evidence.md) defines required checks, coverage, advisory comparisons, and the scanner adoption gate.
- [Network policy](network-policy.md) defines offline defaults, the Docker boundary, and optional release access.

## Implementation entry points

[Executable](../../cmd/vee/main.go) → [CLI dispatch](../../internal/cli/cli.go) → [Review](../../internal/review/review.go)

The implemented contracts link to the source and tests for each step. For a source-first lookup, use the [package specifications](internal/README.md). Their paths follow the Go packages under `internal/`.

See the [documentation index](../README.md) for architecture decisions and development guides.
