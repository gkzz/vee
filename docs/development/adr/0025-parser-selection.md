# Share path selection between Git capture and comparison

**Accepted** in [Discussion #358](https://github.com/gkzz/vee/discussions/358#discussioncomment-20913857).
[Issue #361](https://github.com/gkzz/vee/issues/361) tracks the shared selection work.

## Decision

Keep path selection in `internal/diff`. Let `internal/staged` use it to keep snapshot inputs and check for conflicts. Keep Git access and ancestor checks in `staged`. Let each parser interpret its own format.

A path can select more than one check. For example, a workflow named `Dockerfile.yml` matches both reference checks when both are enabled. Selecting only the first match would hide one result. Supporting files can also matter to a snapshot without declaring dependencies themselves.

## Alternatives and consequences

Separate lists let Git discard a path before a new parser sees it. A single parser for every format would couple unrelated syntax and error handling. Sharing selection keeps both callers consistent while preserving the [existing package boundaries](0015-go-package-layout.md).

Preserve staged and revision results for existing settings. [Custom managers](https://github.com/gkzz/vee/issues/360) follow separately.
