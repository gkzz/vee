# ADR 0009. Separate local comparison, update discovery and service adapters

Status — Accepted, 2026-12-18. [ADR 0010](0010-deterministic-dependency-diffs.md) retains the local comparison boundary and supersedes the discovery and adapter plans.

[ADR 0015](0015-go-package-layout.md) sets the package layout for local comparison and reporting. The discovery and service packages below describe the earlier plan.

## Context

The [product vision](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/product-vision.md#bring-discovery-into-vee) expanded in [#87](https://github.com/gkzz/vee/pull/87) to help users choose updates before changing a manifest. A Renovate Dashboard can propose updates for several ecosystems. Its Markdown format, GitHub pagination and the rules for comparing local declarations can all change independently.

The [garage-ui trial](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/research/dependency-workflow.md#installed-cli-trial) illustrates why local comparison must stand alone. With both commits available locally, vee reported 32 changes, including six downgrades, without contacting a service.

## Decision

[Discussion #98](https://github.com/gkzz/vee/discussions/98#discussioncomment-20490971) combines options B and D. The following table describes the target layout. See the [architecture](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/architecture.md#package-boundaries) for current packages.

| Package under `internal/` | Responsibility |
| --- | --- |
| `diff` | Compare local dependency and toolchain declarations independently of external services. The name follows `vee diff`. |
| `discovery` | Define update candidates and groups, remove duplicates and reconcile pull request states. |
| `updatesource/renovate` | Parse Renovate Dashboard Markdown offline into discovery types. |
| `adapter/github` | Handle GitHub authentication, requests, pagination and response validation. |
| `adapter/osv` | Query OSV and validate responses. |

The application connects these packages and enforces the [network policy](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/specs/network-policy.md). Permission to contact GitHub grants no access to OSV. Each adapter keeps its API response types private to the adapter.

Treat Dashboard content and links as untrusted input. The Renovate parser never follows links. Before sending each request, the GitHub adapter checks that it targets the repository the caller authorized. A pull request link to another repository grants no access to it.

The Renovate parser and GitHub adapter import `discovery`. That package owns the interfaces it consumes and has no dependency on either implementation. Add an interface when a concrete caller needs it. Consider a shared `update` package when a second feature needs the model.

Keep update targets independent of their sources. One Dashboard can describe Go modules, toolchains and npm packages. Adding local pnpm lockfile comparison should leave both the Dashboard parser and GitHub client unchanged.

## Alternatives

A flat layout keeps the initial change small but hides which packages perform network operations. Grouping parsers with service clients has the same drawback. Nesting Renovate under discovery ties the parser to one application feature. Grouping clients by service and parsers by update source makes both boundaries visible.

## Consequences

We accept a larger migration to isolate future changes. Keep package moves separate from behavior changes. Move tests and [package specifications](https://github.com/gkzz/vee/blob/05e33daf21ec39822a5c29083a8fb98aac8a483b/docs/specs/internal/README.md) with their packages and update the architecture as each move lands.

GitHub reports incomplete pagination to discovery. Discovery preserves confirmed results, distinguishes updates awaiting pull request creation and marks unverified pull request states as unknown.

Start with the Renovate Dashboard. Defer other sources and Git hosts, direct version lookups and a plugin registry. This decision leaves existing CLI behavior unchanged.
