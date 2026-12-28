# ADR 0016. Keep workflow policy with callers of the vee-diff composite action

Status — **Accepted**. See [Discussion #173](https://github.com/gkzz/vee/discussions/173#discussioncomment-20646146). [Discussion #194](https://github.com/gkzz/vee/discussions/194#discussioncomment-20667031) amended the executable and commit inputs.

## Context

The [Renovate trial](../testing.md#renovate-trial-in-vee) runs a trusted build of vee and replays its report. A failed comparison can still produce useful output. Copying the shell steps across workflows risks losing that output or masking the failure. Moving checkout and failure policy into the action would also remove control from each repository.

## Decision

The [local extraction in #166](https://github.com/gkzz/vee/issues/166) required an executable and two commit IDs. Managing the CLI and action revisions separately can let them drift. Allow two independent defaults under the [input contract](../../usage/github-actions.md#choosing-the-vee-executable). A single pin selects both the external action and its CLI source. PR workflows can reuse the event commits.

- The caller controls triggers, permissions, checkout, Git history, Go setup and failure policy. The job must work with only `contents: read` and no personal access token or GitHub App credentials. Keep PR code out of trusted execution.
- An explicit `vee-path` must be an absolute path to a trusted executable. Skip Go in this mode and fail on an invalid path. Otherwise, build a temporary CLI for the runner from the trusted action source. For local actions, check out trusted code before loading the action. The vee workflow continues to supply a binary built from the base revision.
- An explicit pair of `base-sha` and `head-sha` takes precedence. If both are absent on `pull_request`, use the event’s base and head. Reject partial pairs and missing endpoints before comparison. Other events require both inputs.
- The composite action compares the three-dot range, captures JSON and runs `vee show` on every nonempty report, including valid incomplete reports. Protect workflow logs. Expose comparison and replay outcomes separately so callers can distinguish partial results, fatal failures and skipped replay without parsing logs. Missing output or failure of either command fails the action.
- The CLI owns comparison, schema selection and rendering under [ADR 0014](0014-report-consumers.md). Offer separate optional controls for mise lock scope and `--mise-min-version`. Preserve CLI defaults and exclude arbitrary shell arguments. Keep [expanded scope](../../specs/mise-lock.md#root-level-grouping) disabled until its contract is complete and implemented.

## Consequences

Test complete, zero-change, incomplete and fatal comparisons offline. Include missing output and verify that replay cannot mask a comparison failure. Check input handling, log protection and failure propagation on a hosted runner.

Pin external actions to a reviewed revision. Fresh runners may need network access and time to download Go modules. Callers with restricted networks can supply a trusted binary. Release binary distribution remains a separate decision under [#114](https://github.com/gkzz/vee/issues/114).
