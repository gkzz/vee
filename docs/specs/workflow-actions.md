# Compare GitHub Actions step references

**Approved** in [Discussion #308](https://github.com/gkzz/vee/discussions/308#discussioncomment-20832888). [Issue #312](https://github.com/gkzz/vee/issues/312) tracks implementation and verification. Follow the [approved JSON v6 contract](report-scope-v6.md) and coordinate fixtures with [#317](https://github.com/gkzz/vee/issues/317).

## Inputs

Enable `--github-actions` for [staged](staged-diff.md) or [revision](revision-diff.md) comparisons. Apply [snapshot protections](git-snapshot.md) to changed regular files directly under `.github/workflows/` with a `.yml` or `.yaml` extension.

Compare literal `jobs.<job>.steps[*].uses` references of the form `owner/repo[/path]@ref`. Preserve tags, branches and commit IDs exactly. Report unknown ordering even for version-like tags. Never execute workflows, fetch actions or resolve refs.

Exclude local actions, Docker steps, job-level reusable workflows, composite action definitions and `actions.lock`. Ignore comments and strings in scripts.

## Matching

Group references by workflow file, job ID and action path. Cancel identical refs one occurrence at a time. Pair a single remaining old ref with a single remaining new ref. Report all other unmatched occurrences as removals and additions.

| Before | After | Expected result within one group |
| --- | --- | --- |
| `v1`, `v2` | `v2`, `v1` | No changes |
| `v1`, `v2` | `v2`, `v3` | One edit from `v1` to `v3` |
| `v1`, `v2` | `v3`, `v4` | Two removals and two additions |

Moving a step between jobs removes one reference and adds another. Report incomplete coverage for expressions in step references or unreadable workflows. Preserve independent changes and keep script contents out of diagnostics.

## Acceptance checks

- Replay [#285](https://github.com/gkzz/vee/pull/285/files) offline in both Git modes. Expect one edit to `actions/github-script` from `v8.0.0` to `v9.0.0`. Identify the workflow and job. The lockfile adds no row.
- Test the matching table, additions, removals, subpaths, changes between commit IDs, job moves, exclusions and incomplete coverage.
- Check text, JSON and [offline replay](show.md), including empty results and combinations with mise checks. Saved reports must distinguish a disabled check from an enabled check with zero changes. Preserve existing behavior when disabled.
