# Roadmap

Start with reports that reviewers can check against a Git diff. Keep comparison local and deterministic under [ADR 0010](adr/0010-deterministic-dependency-diffs.md). [Discussion #169](https://github.com/gkzz/vee/discussions/169) asks what evidence should change these priorities.

## Current support

Both diff modes compare [Go requirements](specs/staged-diff.md), [npm declarations](specs/package-json.md) and [mise tools](specs/mise.md). The optional [mise lock comparison](specs/mise-lock.md) pairs the configuration and lockfile under `.config/mise/` and reads formats 1 and 4. A pnpm tool update in mise says nothing about changes in `pnpm-lock.yaml`.

## Review real updates

[Issue #114](https://github.com/gkzz/vee/issues/114) keeps vee on v0.0.x and release workflow work on hold. Record representative dotfiles and vee PRs, expected and observed changes, and unresolved gaps before revisiting that hold.

1. Compare the [Renovate trial](testing.md#renovate-trial-in-vee) with the actual PR diff. Record missed, extra and duplicate updates, review time and replay results. The [historical replays](testing.md#historical-replay-with-format-4-support) include a joint update. [Discussion #163](https://github.com/gkzz/vee/discussions/163) still requires a real lock-only PR. Keep Renovate policies unchanged.
2. Turn discrepancies into sanitized fixtures for both diff modes and offline replay. Check that a joint update counts once and a lock-only update remains visible.
3. Check why a report has no rows. An unchanged supported request and an edit outside coverage can both yield an empty report. Record the distinction against Git during review. An incomplete comparison must keep confirmed changes and diagnostics, omit the total and exit 1.

## Report consumers

[ADR 0014](adr/0014-report-consumers.md) separates comparison from presentation. [`vee show`](specs/show.md) already replays saved JSON v1 and v2 reports without a checkout.

Next, agree on a contract for `vee github summary`. Check whether reviewers can see confirmed changes and incomplete status in a job summary from the saved report. Verify that successful delivery preserves the workflow's comparison failure.

Consider a reusable GitHub Action only if Renovate reviews reveal repeated setup that warrants maintenance. Compare that cost with the [local composite action work](https://github.com/gkzz/vee/issues/166). Keep comparison and rendering in the CLI.

## Comparison and report compatibility

In parallel with the trial, address [approved root-level mise grouping](https://github.com/gkzz/vee/discussions/168). Decide the report representation and CLI format selection before implementation. Test two configurations updating the same tool, including a partial failure. Reviewers need both paths and each confirmed update.

Keep JSON v1 and v2 behavior stable. Replay archived reports and test direct JSON consumers. Consider additive fields only if older readers keep the correct counts and meaning. If they could silently lose updates, consider a separate schema version that they can explicitly reject. No particular version is required.

Keep extraction of ecosystem-specific declarations, matching by identity and version ordering separate within the [existing packages](adr/0015-go-package-layout.md). Distinguish a requested constraint from a resolved version recorded in a lockfile. vee never resolves the graph. Look for repeated rules in fixtures before sharing code.

## Candidates for wider coverage

Use a real missed update to choose among these candidates. Require a reproducible fixture, clear matching rules and an agreed scope before adding support. Revisit the [non-goals](non-goals.md) before expanding lockfile coverage.

| Candidate | Evidence to seek |
| --- | --- |
| New mise.lock formats | If format 5 appears in a PR, verify request matching and ambiguous entries against formats 1 and 4. The input format number is independent of the vee JSON schema. |
| GitHub Actions and Dockerfile | Start with literal action pins or base images if reviewers miss those edits. Check how expressions and build arguments limit coverage. |
| Terraform | Pair `required_providers` constraints with selections in `.terraform.lock.hcl` by provider address. Check aliases and lock-only changes. |
| npm and pnpm lockfiles | First show where declaration reports miss useful changes. Test whether reviewers can distinguish direct updates from transitive churn without installing packages. |

## Performance and stability

Benchmark both modes on a large repository with recorded revisions and tool versions. Measure elapsed time, memory and Git object reads separately from saved report replay. Optimize Git reads if profiling shows they dominate. Compare before and after on the same inputs and verify identical reports, diagnostics, exit codes and staged snapshot checks.
