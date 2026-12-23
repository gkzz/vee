# ADR 0016. Keep workflow policy with callers of the vee-diff composite action

Status — **Accepted**. See [Discussion #173](https://github.com/gkzz/vee/discussions/173#discussioncomment-20646146).

## Context

The [Renovate trial](../testing.md#renovate-trial-in-vee) runs a trusted build of vee and replays its report. A failed comparison can still produce useful output. Copying the shell steps across workflows risks losing that output or masking the failure. Moving checkout and failure policy into the action would also remove control from each repository.

## Decision

Start with the [local extraction in #166](https://github.com/gkzz/vee/issues/166). Split responsibilities as follows.

- The caller selects triggers, read-only permissions, checkout depth, base and head commits, and whether failures block the workflow. It supplies a trusted binary by explicit path. In vee, build from the base revision. Keep PR code out of trusted execution.
- The composite action compares the three-dot range, captures JSON and runs `vee show` on every nonempty report, including valid incomplete reports. Protect workflow logs. Expose comparison and replay outcomes separately so callers can distinguish partial results, fatal failures and skipped replay without parsing logs. Missing output or failure of either command fails the action.
- The CLI owns comparison, schema selection and rendering under [ADR 0014](0014-report-consumers.md). Offer separate optional controls for mise lock scope and `--mise-min-version`. Preserve CLI defaults and exclude arbitrary shell arguments. Keep [expanded scope](../specs/mise-lock.md#root-level-grouping) disabled until its contract is complete and implemented.

## Consequences

Test complete, zero-change, incomplete and fatal comparisons offline. Include missing output and verify that replay cannot mask a comparison failure. Check input handling, log protection and failure propagation on a hosted runner.

Decide distribution separately under the [roadmap](../roadmap.md#later). Compare repeated steps in vee, dotfiles and maestro-playground with the costs of binary setup and pin updates. If the savings justify sharing the action, prefer `gkzz/vee/.github/actions/vee-diff@<full-commit-sha>`. This decision leaves external workflows and Renovate policies unchanged.
