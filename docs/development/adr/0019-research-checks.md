# ADR 0019. Separate research checks from documentation and product checks

Status — **Accepted**. See the [decision in #237](https://github.com/gkzz/vee/discussions/237#discussioncomment-20769092).

## Context

[Lint on #191](https://github.com/gkzz/vee/actions/runs/51930562138/job/160558379867) stopped before checking documentation when a textlint update removed packages the pnpm experiment used.
[#238](https://github.com/gkzz/vee/pull/238) gave the experiment its own manifest and lockfile. Sharing jobs still lets a research failure skip unrelated checks.

## Decision

Keep experiments in this repository while they share code or fixtures with vee. Keep the public CLI and JSON contract unchanged.
Run pnpm regression checks in a separate Linux job in Test on every PR, pushes to main and manual runs.
Use the same Make targets locally and in CI. Install pinned tools and dependencies before running tests offline.
Run the Go policy checks once through the Node.js integration test target.

Keep the [Renovate observation job](../../../.github/workflows/test.yml) separate. It reads the trusted base revision and reports on real updates.

Two parts of this decision remain open for implementation.

- [#241](https://github.com/gkzz/vee/issues/241) tracks grouping minor and patch research updates separately in Renovate while keeping major updates individual.
- [#242](https://github.com/gkzz/vee/issues/242) tracks recording the research lockfile revision with trial results.

## Consequences

A separate job adds runner setup time but lets documentation and product checks finish independently.
Keep research failures visible. Collect runtime and failure data before requiring the check for merges.
A separate workflow could support different triggers or permissions later. A separate repository would complicate access to the internal report package.

Use [#239](https://github.com/gkzz/vee/issues/239) to track implementation and verification.
Removing the research directory and regression job must leave documentation lint, product builds and product tests working without further edits.
After [#222](https://github.com/gkzz/vee/issues/222), decide which checks to promote, keep or retire.
