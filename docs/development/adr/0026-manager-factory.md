# Build independent checks with a shared manager factory

**Accepted** in [Discussion #368](https://github.com/gkzz/vee/discussions/368#discussioncomment-20914984). [#369](https://github.com/gkzz/vee/issues/369) tracks the factory and [#370](https://github.com/gkzz/vee/issues/370) tracks its integration.

## Decision

A parser owns format-specific behavior. Registration makes that behavior available to callers through a common contract. Keep the existing workflow and Dockerfile parsers in their own packages. Register them explicitly in `internal/manager`.

Build an immutable list of enabled checks once per comparison from effective settings. Each check owns its identity, input selection and evaluation. All applicable checks receive the same captured bytes. Registration order gives no check priority.

Extend [ADR 0015](0015-go-package-layout.md) and [ADR 0025](0025-parser-selection.md) with these boundaries.

- `manager` imports concrete parsers. Parsers do not import the factory or callers.
- `staged` owns Git access and revalidation. `diff` coordinates selection and comparison.
- `compare` and `report` keep classification, rendering and replay outside the factory.

## Alternatives and consequences

Registration in `diff` would keep parser dependencies in generic dispatch. Asking each caller to assemble checks could give preview and comparison different scopes. A shared factory avoids both risks without mutable global state or executable plugins.

Register the future regex implementation once and expand each named rule into an independent check. Validation can reuse rule definitions without reading files. Preview can reuse selection on proposed settings. See [#360](https://github.com/gkzz/vee/issues/360).

Defer a common parsed representation and migration of Go, npm and mise until their needs are clear. Keep pnpm research separate.
