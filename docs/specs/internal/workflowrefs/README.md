# Workflow reference comparison

**Approved** in [Discussion #308](https://github.com/gkzz/vee/discussions/308#discussioncomment-20832888). The [workflow step contract](../../workflow-actions.md) owns product scope and matching behavior.

The package compares one workflow file at a time. Callers provide the repository path and snapshot bytes to `CompareDetailed(path string, before, after []byte) ([]Change, []Issue)`. `InScope(path string) bool` reports whether a path is eligible. Each `Issue` identifies an affected job with `Job`; `Unreadable` marks a snapshot that could not be parsed and carries no job ID. The compatibility `Compare` wrapper returns whether the issue list is nonempty. A nil byte slice means that the file is absent on that side. The package does not read files, access Git, execute workflows, fetch actions or resolve references.

Callers select regular files. The package accepts only direct paths under `.github/workflows/` ending in `.yml` or `.yaml`. Other paths produce no changes and complete coverage.

## Extraction

Read one YAML document and inspect only `jobs.<job-id>.steps[*].uses`. Follow YAML aliases for jobs, step lists, steps and literal `uses` values. Count each occurrence under the job ID that uses it. If repeated traversal exceeds the parser budget, report an unreadable workflow. Preserve the job ID and literal action identity and ref. Require one `@` separator between `owner/repo[/path]` and the literal ref. Check the owner and repository separately from the optional subpath. Reject unsupported identities with a job-scoped issue. Do not normalize case, tags, branches or commit IDs.

Ignore comments and strings outside a step's `uses` field, job-level reusable workflow references, local actions and Docker steps. A step reference containing an expression or unsupported external reference returns a job-scoped issue. Malformed YAML or more than one document returns an unreadable issue and no changes for the file. Continue comparing other jobs when a step reference is indeterminate. When the action is unknown, keep unique literal edits in that job. If the expression identifies an action, limit uncertainty to that action in the same job.

Suppress an addition only if an unresolved reference in the earlier snapshot could match it. Apply the same rule to removals using the later snapshot. Keep literal additions in new files and literal removals in deleted files alongside the job issue. If a whole snapshot cannot be parsed, return no changes for that file and mark coverage incomplete.

## Matching and output

Group by job ID and action identity within the supplied workflow file. Cancel identical refs one occurrence at a time. If exactly one old and one new ref remain in a group, return one change. Otherwise, return the unmatched old refs as removals and unmatched new refs as additions.

`Change.Job` identifies the job, `Change.Action` identifies `owner/repo[/path]`, and `Before` and `After` contain only the exact refs. An empty side represents an addition or removal. Return deterministic ordering by job, action and source order within each side.

Job-scoped issues are deduplicated and sorted by job ID. Unreadable issues replace all job-scoped issues for the file. Confirmed changes remain independent of issues. Callers add the workflow path and combine per-file results with other checks.
