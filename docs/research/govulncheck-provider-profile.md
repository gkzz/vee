# govulncheck provider profile investigation

Scope: documentation and pinned source inspection for v1.9.0 and v1.10.0. No provider execution was performed.

## Public modes and inputs

`govulncheck ./...` loads Go source and checks vulnerable symbols. Package mode reports results at imported package scope. The public `-scan=module` mode still creates a package graph and derives modules from loaded packages and their imports. It accepts no positional package patterns. A scan of staged manifests alone cannot establish coverage of every `require`. A source profile would need captured source, known Go build inputs and validation that the resulting graph meets the required review scope. The MVP review does not run project builds or tests. [Command documentation](https://pkg.go.dev/golang.org/x/vuln@v1.10.0/cmd/govulncheck) · [Flags](https://github.com/golang/vuln/blob/v1.10.0/internal/scan/flags.go#L35-L45) · [Package loading](https://github.com/golang/vuln/blob/v1.10.0/internal/vulncheck/packages.go#L184-L222)

## Exact version query

The internal `-mode=query` accepts module/version queries and emits deduplicated OSV records. Its output has no per-target completion or finding messages. In both pins, the client returns an empty list when no candidate matches. When any candidate matches, it returns the original candidate list. Mixed candidates can yield false positives. This is a source finding. Source scanning has a separate applicability pass. [v1.9.0 client](https://github.com/golang/vuln/blob/v1.9.0/internal/client/client.go#L250-L275) · [v1.10.0 client](https://github.com/golang/vuln/blob/v1.10.0/internal/client/client.go#L250-L275) · [Query](https://github.com/golang/vuln/blob/v1.10.0/internal/scan/query.go#L15-L48) · [Source matching](https://github.com/golang/vuln/blob/v1.10.0/internal/vulncheck/source.go#L55-L94)

## Structured results and offline operation

The JSON stream provides configuration, scope information in the SBOM, OSV records and finding messages. Use findings to establish reported observations and join advisory metadata by ID. SBOM entries describe the loaded graph. Check execution status and stream completeness separately. JSON exit zero means normal completion with or without findings. A failure can leave a partial stream. The DB update time is best effort, so bind both sides to independently identified immutable bytes. [JSON protocol](https://github.com/golang/vuln/blob/v1.10.0/internal/govulncheck/govulncheck.go#L29-L101) · [Scan setup](https://github.com/golang/vuln/blob/v1.10.0/internal/scan/run.go#L50-L99) · [Exit codes](https://pkg.go.dev/golang.org/x/vuln@v1.10.0/cmd/govulncheck#hdr-Exit_codes)

Prepare the official [DB archive](https://vuln.go.dev/vulndb.zip) separately. The documented layout includes indexes and records under `ID/`. An extracted read-only copy is a candidate for `-db=file:///…`. A local DB controls advisory requests. A source profile must also account for Go package loading, toolchain selection, module and checksum access, workspace selection, external package drivers and telemetry. Prepare the module cache in advance and check that missing inputs fail without network fallback. Test application controls and enforced isolation separately. [Database layout](https://go.dev/doc/security/vuln/database#bulk-download) · [Toolchain selection](https://go.dev/doc/toolchain) · [Go telemetry](https://go.dev/doc/telemetry#configuration)

## renodash reference

The pinned renodash workflow runs two independent Linux audit jobs. The Node job uses Node 24.22.3 and pnpm 12.20.0 and calls `pnpm audit`. The Go job uses Go 1.27.4 and installs govulncheck v1.9.0 by commit. It runs `govulncheck ./...`. The workflow lets nonzero exits fail the audit step. It has no structured comparison. pnpm audit queries the registry, so the workflow does not establish a local-only profile for vee. [Workflow](https://github.com/gkzz/renodash/blob/3b4da486d23fdb7946662e2bd11ee66c0b593c83/.github/workflows/lint.yml) · [Tool pins](https://github.com/gkzz/renodash/blob/3b4da486d23fdb7946662e2bd11ee66c0b593c83/.config/mise/config.toml) · [pnpm audit](https://pnpm.io/cli/audit)

[renodash PR #149](https://github.com/gkzz/renodash/pull/149) describes opt-in exact-coordinate online evidence and preserves partial results and uncertainty. That separation informs vee's observation contract. Its network acquisition is outside vee's default review boundary. [Pinned collection specification](https://github.com/gkzz/renodash/blob/8915d4c66ebaa5cfd849c81ded2d657396cd0c36/docs/specs/internal/adapters/osv/collection.md)
