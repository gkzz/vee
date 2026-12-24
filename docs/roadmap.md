# Roadmap

[Discussion #169](https://github.com/gkzz/vee/discussions/169#discussioncomment-20645229) sets priorities based on what reviewers see in real dependency updates. [Issue #114](https://github.com/gkzz/vee/issues/114) tracks release preparation. The version headings below describe planning priorities. They do not set release dates or approve new behavior.

Keep comparison local, deterministic and usable without project settings under [ADR 0010](adr/0010-deterministic-dependency-diffs.md). Preserve offline replay of JSON v1, v2 and v3 with [`vee show`](specs/show.md) without a checkout or project settings.

## Current support

Both diff modes compare [Go requirements](specs/staged-diff.md), [npm declarations](specs/package-json.md) and [mise tools](specs/mise.md). The optional [mise lock comparison](specs/mise-lock.md) reads formats 1 and 4. Use `--mise-lock` for the pair under `.config/mise/` or `--mise-lock-expanded` to include [root-level pairs](specs/mise-lock.md#root-level-grouping). A pnpm tool update in mise says nothing about changes in `pnpm-lock.yaml`.

The CLI already reads a root [`.veerc.json`](../README.md#use-project-settings) with `vee diff --config`. The [action](adr/0016-vee-diff-action.md) exposes separate flags for the mise `min_version` field and the fixed lockfile pair.

## Now

### v0.1.0 release review

Follow the [release PR guide](release.md) for the version decision, review and approval gates in #85 and #114.

The trial showed that a reviewer can distinguish a changed request, a changed locked version and a gap in coverage. [Hosted declaration checks](https://github.com/gkzz/vee/issues/192#issuecomment-8017639180) found each requested upgrade once. [Incomplete comparisons](https://github.com/gkzz/vee/issues/114#issuecomment-8017877920) retained confirmed upgrades and diagnostics during replay. The [Maestro trial](https://github.com/gkzz/vee/issues/114#issuecomment-8018960215) counted one locked version change with an unchanged request, both locally and on a hosted runner.

The maintainer accepted [maestro-playground #91](https://github.com/gkzz/maestro-playground/pull/91) for the lock-only check in [Discussion #163](https://github.com/gkzz/vee/discussions/163). The trial temporarily changed the update policy in maestro-playground and left the policies in vee and dotfiles unchanged. Release preparation can proceed. Tagging and publication still require separate approval.

| Remaining work | Evidence for the release decision |
| --- | --- |
| [Review release notes](https://github.com/gkzz/vee/issues/115) | Check historical PRs against the retained implementation. Review inclusion separately from automatic labels. |
| [Test one candidate](https://github.com/gkzz/vee/issues/116) | Build amd64 and arm64 archives for Windows, macOS and Linux from one commit. Run the Linux amd64 archive. |
| [Verify installation](https://github.com/gkzz/vee/issues/85) | Follow the quickstart outside the checkout. Record the candidate SHA, test, vet and build results, limitations and maintainer approval before tagging. |

### Review real updates

Record dotfiles and vee PRs in [#114](https://github.com/gkzz/vee/issues/114). Include the base and head commits, vee version and options so another reviewer can reproduce each result. Record expected and actual changes, review time, unresolved gaps and offline replay results. Note when reviewers had to reopen the diff to explain a report.

1. Compare the [Renovate trial](testing.md#renovate-trial-in-vee) with the actual PR diff. The [historical replays](testing.md#historical-replay-with-format-4-support) include a joint update. Keep the update policies in vee and dotfiles unchanged.
2. Turn discrepancies into sanitized fixtures for both diff modes and offline replay. Check that a declaration-only change and a joint update each count once and a lock-only update remains visible.
3. Check why a report has no rows. An unchanged supported request and an edit outside coverage can both yield an empty report. Record the distinction against Git during review. An incomplete comparison must keep confirmed changes and diagnostics, omit the total and exit 1.

[ADR 0016](adr/0016-vee-diff-action.md) defines the split for the [local composite action](https://github.com/gkzz/vee/issues/166). Check that replay preserves confirmed changes and that callers can distinguish comparison failure from replay failure.

## Next

### v0.2.0 candidate focus

Check whether reviewers can use the same comparison scope locally and in CI and catch an invalid settings change before it becomes the baseline. Start with the next real settings change in [#186](https://github.com/gkzz/vee/issues/186).

1. Compare the same commits using `--config` locally and the current action inputs in CI. Record differences in coverage, JSON version and reported updates. In particular, check whether a root lockfile update is visible in both reports.
2. Check the proposed settings at the candidate commit separately. Record whether the existing check caught the problem and whether the documented recovery worked.
3. If reviewers repeatedly miss changes or need to duplicate settings, bring the examples to [Discussion #185](https://github.com/gkzz/vee/discussions/185) before changing the CLI or action. If the current workflow suffices, use the review findings below to choose another priority.

### Check demand for shared settings

The [current implementation](https://github.com/gkzz/vee/pull/188) reads settings from HEAD for staged comparisons and the merge base for revision comparisons. A new file in a PR cannot change that review's scope or prove its own validity. Use the [candidate check](../README.md#check-a-proposed-settings-file) to catch errors in the proposed file.

Before revisiting the [explicit opt-in](specs/project-settings.md), check whether shared scripts solve the problem. Identify consumers that require a fixed JSON version and estimate their migration costs.

The [discovery experiment](https://github.com/gkzz/vee/pull/189) found no evidence of a recurring missed update. Keep the current pairs. Revisit [discovery](https://github.com/gkzz/vee/issues/182) after a missed review and [workspace association](https://github.com/gkzz/vee/issues/183) when known pairs cannot explain a shared lock.

### Comparison and report compatibility

Verify [root-level mise grouping](https://github.com/gkzz/vee/discussions/168) under the scope rules in [#170](https://github.com/gkzz/vee/discussions/170#discussioncomment-20645901), JSON v3 in [#176](https://github.com/gkzz/vee/discussions/176#discussioncomment-20647767) and the `--mise-lock-expanded` option in [#178](https://github.com/gkzz/vee/discussions/178). Check two configurations updating the same tool, partial failures and archived v1/v2 replay.

Keep extraction of ecosystem-specific declarations, matching by identity and version ordering separate within the [existing packages](adr/0015-go-package-layout.md). Distinguish a requested constraint from a resolved version recorded in a lockfile. vee never resolves the graph. Look for repeated rules in fixtures before sharing code.

### Other priorities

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
