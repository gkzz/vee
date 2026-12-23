# Roadmap

[Discussion #169](https://github.com/gkzz/vee/discussions/169#discussioncomment-20645229) sets priorities based on what reviewers see in real dependency updates. [Issue #114](https://github.com/gkzz/vee/issues/114) keeps vee on v0.0.x and release work on hold during the trial. The candidates below are optional. Revisit the hold using the trial results.

Keep comparison local, deterministic and usable without configuration under [ADR 0010](adr/0010-deterministic-dependency-diffs.md). Preserve JSON v1 and v2 behavior and offline replay with [`vee show`](specs/show.md) without a checkout or project settings.

## Current support

Both diff modes compare [Go requirements](specs/staged-diff.md), [npm declarations](specs/package-json.md) and [mise tools](specs/mise.md). The optional [mise lock comparison](specs/mise-lock.md) pairs the configuration and lockfile under `.config/mise/` and reads formats 1 and 4. A pnpm tool update in mise says nothing about changes in `pnpm-lock.yaml`.

## Now

Review real updates, work on root-level mise grouping and study settings needs in parallel.

### Review real updates

Record dotfiles and vee PRs in [#114](https://github.com/gkzz/vee/issues/114). Include the base and head commits, vee version and options so another reviewer can reproduce each result. Record expected and actual changes, review time, unresolved gaps and offline replay results. Note when reviewers had to reopen the diff to explain a report.

1. Compare the [Renovate trial](testing.md#renovate-trial-in-vee) with the actual PR diff. Record missed, extra and duplicate updates, review time and replay results. The [historical replays](testing.md#historical-replay-with-format-4-support) include a joint update. [Discussion #163](https://github.com/gkzz/vee/discussions/163) still requires a real lock-only PR. Keep Renovate policies unchanged.
2. Turn discrepancies into sanitized fixtures for both diff modes and offline replay. Check that a declaration-only change and a joint update each count once and a lock-only update remains visible.
3. Check why a report has no rows. An unchanged supported request and an edit outside coverage can both yield an empty report. Record the distinction against Git during review. An incomplete comparison must keep confirmed changes and diagnostics, omit the total and exit 1.

[ADR 0016](adr/0016-vee-diff-action.md) defines the split for the [local composite action](https://github.com/gkzz/vee/issues/166). Check that replay preserves confirmed changes and that callers can distinguish comparison failure from replay failure.

### Check demand for shared settings

Track two questions separately in each review.

- Do different local and CI options change the review outcome for the same snapshots? Revisit [project settings](https://github.com/gkzz/vee/discussions/124) if discrepancies recur.
- Does a downstream consumer require a fixed JSON version? Check whether the workflow can already select it.

If we revisit settings, test a PR that changes both settings and a lockfile. Could the proposed settings hide the update? Try one baseline for both snapshots. Leave the file name, source and precedence open.

### Comparison and report compatibility

In parallel with the trial, address [approved root-level mise grouping](https://github.com/gkzz/vee/discussions/168). [Discussion #170](https://github.com/gkzz/vee/discussions/170#discussioncomment-20645901) approved explicit scope selection. Apply the [reader checks from #172](testing.md#multi-pair-report-compatibility) before choosing the encoding and implementing the feature. Test two configurations updating the same tool, including a partial failure. Reviewers need both paths and each confirmed update.

Keep JSON v1 and v2 behavior stable. Replay archived reports and test direct JSON consumers. Consider additive fields only if older readers keep the correct counts and meaning. If they could silently lose updates, consider a separate schema version that they can explicitly reject. No particular version is required.

Keep extraction of ecosystem-specific declarations, matching by identity and version ordering separate within the [existing packages](adr/0015-go-package-layout.md). Distinguish a requested constraint from a resolved version recorded in a lockfile. vee never resolves the graph. Look for repeated rules in fixtures before sharing code.

## Next

Fix incorrect comparisons first. Then use the findings in #114 to choose the next improvement.

| Review finding | Next step |
| --- | --- |
| Missing, extra or duplicate updates within supported inputs | Reproduce the error and verify the fix in both modes and offline replay. |
| Reviewers struggle to interpret correct results | Consider a job summary under [ADR 0014](adr/0014-report-consumers.md). |
| An unsupported dependency affects a review decision | Investigate that dependency type with a real example. |
| Consumers lose information when reading a saved report | Review the report contract with those consumers. |

### Report consumers

Agree on a contract before building `vee github summary`. Check whether reviewers can see confirmed changes and incomplete status from the saved report alone. Verify that successful delivery preserves the workflow's comparison failure.

### Candidates for wider coverage

Use a real missed update to choose among these candidates. Require a reproducible fixture, clear matching rules and an agreed scope before adding support. Revisit the [non-goals](non-goals.md) before expanding lockfile coverage.

| Candidate | Evidence to seek |
| --- | --- |
| New mise.lock formats | If format 5 appears in a PR, verify request matching and ambiguous entries against formats 1 and 4. The input format number is independent of the vee JSON schema. |
| GitHub Actions and Dockerfile | Start with literal action pins or base images if reviewers miss those edits. Check how expressions and build arguments limit coverage. |
| Terraform | Pair `required_providers` constraints with selections in `.terraform.lock.hcl` by provider address. Check aliases and lock-only changes. |
| npm and pnpm lockfiles | First show where declaration reports miss useful changes. Test whether reviewers can distinguish direct updates from transitive churn without installing packages. |

## Later

Decide whether to distribute the local action after comparing setup in vee, dotfiles and maestro-playground. Weigh the steps saved against binary setup and pin maintenance.

### Performance and stability

Benchmark both modes on a large repository with recorded revisions and tool versions. Measure elapsed time, memory and Git object reads separately from saved report replay. Optimize Git reads if profiling shows they dominate. Compare before and after on the same inputs and verify identical reports, diagnostics, exit codes and staged snapshot checks.
