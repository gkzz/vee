# Keep experimental documentation separate

**Accepted** in [Discussion #340](https://github.com/gkzz/vee/discussions/340).

The pnpm experiment spread instructions across evaluation notes, design records and a specification. Readers had to work out which steps still applied. Including experiments in the main usage guides would make them easier to find but could imply stable support.

## Decision

Default to one page per experiment under `docs/experimental/`. Mark the feature as experimental and warn that it may change or disappear in any release. Explain what it checks, how to run it, how to read results and where coverage ends.

Keep other material only when users need it to run the experiment or maintainers need it to maintain the implementation, reproduce important results or understand essential decisions. Remove duplicate and obsolete instructions. Link to issues and discussions for history.

When a feature becomes stable, move instructions to `docs/usage/` and document supported behavior in `docs/specs/` as needed. Remove obsolete pages when retiring a feature. [Issue #244](https://github.com/gkzz/vee/issues/244) tracks the separate decision on pnpm support.
