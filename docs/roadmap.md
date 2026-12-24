# Roadmap

[Discussion #169](https://github.com/gkzz/vee/discussions/169#discussioncomment-20645229) sets priorities based on what reviewers see in real dependency updates. [Issue #114](https://github.com/gkzz/vee/issues/114) tracks release preparation. The version headings below describe planning priorities. They do not set release dates or approve new behavior.

Keep comparison local, deterministic and usable without project settings under [ADR 0010](adr/0010-deterministic-dependency-diffs.md). Preserve offline replay of JSON v1, v2 and v3 with [`vee show`](specs/show.md) without a checkout or project settings.

## Current support

See [usage](usage.md) for the current CLI and [comparison contracts](specs/README.md#comparison-contracts) for supported inputs.

## Now

### v0.1.0 release review

The [lock-only trial](testing.md#mise-validation) cleared the way for candidate checks. Follow the [release decision](adr/0018-release-labels.md#consequences) before tagging or publishing.

| Remaining work | Evidence for the release decision |
| --- | --- |
| Finalize release notes | Compare the [initial preview](https://github.com/gkzz/vee/issues/115#issuecomment-8019517528) with the changes present in the candidate. |
| Check the candidate build | Repeat the [archive checks](testing.md#release-candidate-checks) on the selected commit. The [previous run](https://github.com/gkzz/vee/issues/116#issuecomment-8019581862) tested the PR merge revision. |
| [Verify installation](https://github.com/gkzz/vee/issues/85) | Follow the [Quick Start](../README.md#quick-start) and test the CLI outside the checkout. Record the candidate SHA, test, vet and build results, and limitations. |

### Review real updates

Record ongoing dependency reviews, CI logs and offline replay in [#202](https://github.com/gkzz/vee/issues/202). Keep release work in [#114](https://github.com/gkzz/vee/issues/114). Turn discrepancies into sanitized fixtures for both diff modes and offline replay.

## Next

### v0.2.0 candidate focus

Check whether reviewers can use the same comparison scope locally and in CI and catch an invalid settings change before it becomes the baseline. Start with the next real settings change in [#186](https://github.com/gkzz/vee/issues/186).

1. Compare the same commits using `--config` locally and the current action inputs in CI. Record differences in coverage, JSON version and reported updates. In particular, check whether a root lockfile update is visible in both reports.
2. Run the [candidate settings check](usage.md#check-a-proposed-settings-file). Record whether the existing check caught the problem and whether the documented recovery worked.
3. If reviewers repeatedly miss changes or need to duplicate settings, bring the examples to [Discussion #185](https://github.com/gkzz/vee/discussions/185) before changing the CLI or action. If the current workflow suffices, use the review findings below to choose another priority.

### Check demand for shared settings

Before revisiting the [explicit opt-in](specs/project-settings.md), check whether shared scripts solve the problem. Identify consumers that require a fixed JSON version and estimate their migration costs.

The [discovery experiment](https://github.com/gkzz/vee/pull/189) found no evidence of a recurring missed update. Keep the current pairs. Revisit [discovery](https://github.com/gkzz/vee/issues/182) after a missed review and [workspace association](https://github.com/gkzz/vee/issues/183) when known pairs cannot explain a shared lock.

### Comparison and report compatibility

Use the [report compatibility checks](testing.md#multi-pair-report-compatibility) when changing the representation of grouped updates.

Keep extraction of ecosystem-specific declarations, matching by identity and version ordering separate within the [existing packages](adr/0015-go-package-layout.md). Distinguish a requested constraint from a resolved version recorded in a lockfile. vee never resolves the graph. Look for repeated rules in fixtures before sharing code.

### Other priorities

Fix incorrect comparisons first. Then use the findings in #202 to choose the next improvement.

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
