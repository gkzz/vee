# Roadmap

## Current support

Both diff modes compare [Go requirements](specs/staged-diff.md), [npm declarations](specs/package-json.md) and [mise tools](specs/mise.md) in local Git snapshots. For example, vee can show a pnpm version change in the mise tools table. It does not read pnpm lockfiles.

## Review real updates

[Issue #114](https://github.com/gkzz/vee/issues/114) keeps vee on v0.0.x while we test it on dependency updates in dotfiles and vee. Compare each report with the Git diff. Record expected and observed results, including gaps in coverage. Release workflow work stays on hold during this trial.

## Report consumers

[ADR 0014](adr/0014-report-consumers.md) sets the order of work.

1. Separate comparison from report output while preserving both diff modes.
2. Display saved reports without a Git checkout using [`vee show`](specs/show.md).
3. Define and build `vee github summary` to append a job summary.
4. Test the CLI on Renovate pull requests before adding a GitHub Action.

Each new command needs its own agreed contract. See the [specification index](specs/README.md) for current behavior and [non-goals](non-goals.md) for exclusions.
