# ADR 0011. Compare package.json dependency declarations

Status — Accepted, 2026-12-19. See [Discussion #117](https://github.com/gkzz/vee/discussions/117).

## Context

[ADR 0010](0010-deterministic-dependency-diffs.md) focused vee on Go requirements in `go.mod`. The [dogfooding plan](https://github.com/gkzz/vee/issues/114) includes npm updates in dotfiles and vee. [Discussion #110](https://github.com/gkzz/vee/discussions/110) first examined package.json, mise and lockfile support, then retained the Go-only scope. A later proposal narrowed the request to package.json declarations.

For example, a change from `"widget": "1.0.0"` to `"widget": "2.0.0"` in `dependencies` should be visible beside Go module changes. Lockfiles contain resolved and transitive versions that need package-manager semantics beyond this comparison.

## Decision

Compare changed regular `package.json` files in both staged and revision modes. Read only `dependencies` and `devDependencies`. Do not run a package manager or inspect lockfiles.

Order versions only when both values are exact numeric `x.y.z` versions. Preserve other edits and report their order as unknown. Include the section in text and JSON results.

The [approved package.json specification](../../specs/package-json.md) is the behavioral contract.

## Relationship to ADR 0010

ADR 0011 supersedes ADR 0010 only on manifest scope. Comparisons remain deterministic and local. They do not access the network, resolve dependencies or assess security. Go requirements remain supported. This decision excludes npm lockfiles.

[ADR 0013](0013-mise.md) later extended comparison to mise tool declarations. The [mise lock contract](../../specs/mise-lock.md) covers optional grouping of requested and locked versions.

## Consequences

Reviewers can see direct npm declaration changes in the same report as Go module changes. vee does not show npm transitive lockfile updates or determine whether a version edit is an upgrade when values are ranges, tags or otherwise outside the exact numeric format. Security and compatibility checks remain separate.
