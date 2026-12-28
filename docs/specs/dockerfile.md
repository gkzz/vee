# Compare Dockerfile base images

**Approved** in [Discussion #309](https://github.com/gkzz/vee/discussions/309#discussioncomment-20832890). [Issue #313](https://github.com/gkzz/vee/issues/313) tracks implementation and verification. Settle [JSON compatibility](https://github.com/gkzz/vee/discussions/311) before implementation.

## Inputs

Enable `--dockerfile` for [staged](staged-diff.md) or [revision](revision-diff.md) comparisons. Use the same parser and [snapshot protections](git-snapshot.md) for changed regular files named `Dockerfile` or matching `Dockerfile.*` at any depth.

Include `Dockerfile.dev`, `Dockerfile.prod` and `services/api/Dockerfile`. Exclude `custom.dockerfile` and `Containerfile`.

Compare literal external images in `FROM [--platform=…] image[:tag][@digest] [AS stage]`. Preserve the registry, port, repository, tag and digest. Keep omitted tags absent. Never infer `latest` or version ordering.

Ignore `scratch`, earlier stage references and image names outside base image declarations. Never build images, contact registries or resolve build arguments. For `FROM ${BASE}` or unsupported syntax that prevents comparison, report incomplete coverage. Preserve confirmed changes elsewhere and keep argument values out of diagnostics.

## Matching

Within each file, match named stages by alias. For unnamed stages, cancel identical declarations first. Pair only unique remaining references to the same image repository. Report ambiguous matches as removals and additions.

A tag and digest edit to one matched declaration counts as one change. A digest edit alone also counts. Switching from an external image to an earlier local stage removes the external dependency.

## Acceptance checks

- Replay [dotfiles #166](https://github.com/gkzz/dotfiles/pull/166/files) offline in both Git modes. Expect one image edit to Node 24.23.0 including the digest and a separate mise edit to Node 24.24.0.
- Test tag-only and digest-only edits, digest additions and removals, omitted tags, registry ports and platform selectors.
- Cover multi-stage builds, reordered stages, renamed aliases, repeated images, local stage references and unresolved arguments. Ignore text that looks like instructions in comments, shell commands and heredocs.
- Check text, JSON and [offline replay](show.md), including empty results and combinations with mise checks. Saved reports must distinguish a disabled check from an enabled check with zero changes. Preserve existing behavior when disabled.
