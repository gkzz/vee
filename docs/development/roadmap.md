# Roadmap

[Discussion #169](https://github.com/gkzz/vee/discussions/169#discussioncomment-20645229) sets priorities from what reviewers see in real dependency updates. [Issue #114](https://github.com/gkzz/vee/issues/114) records release readiness evidence. Version headings describe planning priorities. They do not set release dates or approve behavior.

Keep comparison local, deterministic and usable without project settings under [ADR 0010](adr/0010-deterministic-dependency-diffs.md). Preserve offline replay without a checkout or project settings. The [coverage guide](../usage/dependency-coverage.md) lists available inputs, options and report versions. The [specifications](../specs/README.md) define comparison and replay behavior.

<a name="current-support"></a>

## Priorities

Correct comparisons come first. Then use observed review problems to choose the next improvement. Keep task tool checks opt-in while reviewers record field evidence in [#294](https://github.com/gkzz/vee/issues/294) and [#202](https://github.com/gkzz/vee/issues/202). Revisit the default decision in [#295](https://github.com/gkzz/vee/issues/295).

## Now

### v0.1.0 release review

The trial showed that a reviewer can distinguish a changed request, a changed locked version and a gap in coverage. [Hosted declaration checks](https://github.com/gkzz/vee/issues/192#issuecomment-8017639180) found each requested upgrade once. [Incomplete comparisons](https://github.com/gkzz/vee/issues/114#issuecomment-8017877920) retained confirmed upgrades and diagnostics during replay. The [Maestro trial](https://github.com/gkzz/vee/issues/114#issuecomment-8018960215) counted one locked version change with an unchanged request, both locally and on a hosted runner.

The maintainer accepted [maestro-playground #91](https://github.com/gkzz/maestro-playground/pull/91) for the lock-only check in [Discussion #163](https://github.com/gkzz/vee/discussions/163). The trial temporarily changed the update policy in maestro-playground and left the policies in vee and dotfiles unchanged. Release preparation can proceed. A maintainer approves tagging and publication by [merging the release PR](release.md#approve-and-publish).

| Remaining work | Evidence for the release decision |
| --- | --- |
| [Review release notes](https://github.com/gkzz/vee/issues/115) | Check historical PRs against the retained implementation. Review inclusion separately from automatic labels. |
| [Test one candidate](https://github.com/gkzz/vee/issues/116) | Build amd64 and arm64 archives for Windows, macOS and Linux from one commit. Run the Linux amd64 archive. |
| [Verify installation](https://github.com/gkzz/vee/issues/85) | Follow the quickstart outside the checkout. Record the candidate SHA, test, vet and build results, limitations and maintainer approval before tagging. |

### Review real updates

Record dotfiles and vee PRs in [#114](https://github.com/gkzz/vee/issues/114). Include the base and head commits, vee version and options so another reviewer can reproduce each result. Record expected and actual changes, review time, unresolved gaps and offline replay results. Note when reviewers had to reopen the diff to explain a report.

1. Compare the [Renovate trial](testing.md#renovate-trial-in-vee) with the actual PR diff. The [historical replays](testing.md#historical-replay-with-format-4-support) include a joint update. Keep the update policies in vee and dotfiles unchanged.
2. Turn discrepancies into sanitized fixtures for both diff modes and offline replay. Keep expected results tied to the [coverage guide](../usage/dependency-coverage.md) and the relevant [specification](../specs/README.md). Check that a declaration-only change and a joint update each count once and a lock-only update remains visible.
3. Check empty reports against the changed files and the [coverage guide](../usage/dependency-coverage.md). Record whether the enabled checks covered the edit. For incomplete-result behavior, use the [authoritative comparison specifications](../specs/README.md).

[ADR 0016](adr/0016-vee-diff-action.md) defines the split for the [local composite action](https://github.com/gkzz/vee/issues/166). Check that replay preserves confirmed changes and that callers can distinguish comparison failure from replay failure.

<a name="next"></a>

## Future work

### v0.2.0 candidate focus

Check whether reviewers can use the same comparison scope locally and in CI and catch an invalid settings change before it becomes the baseline. Start with the next real settings change in [#186](https://github.com/gkzz/vee/issues/186).

1. Compare the same commits locally and in CI using the [settings](../specs/project-settings.md) and [Action](../usage/github-actions.md) entry points. Record differences in coverage, report version and updates, including root lockfile changes.
2. Check proposed settings at the candidate commit using the documented [settings validation workflow](../specs/project-settings.md#check-a-proposed-settings-file). Record whether it caught the problem and whether recovery worked.
3. If reviewers repeatedly miss changes or need to duplicate settings, bring the examples to [Discussion #185](https://github.com/gkzz/vee/discussions/185) before changing the CLI or action. If the current workflow suffices, use the review findings below to choose another priority.

### Check demand for shared settings

The implementation in [#188](https://github.com/gkzz/vee/pull/188) reads settings from the baseline snapshot. The [project settings specification](../specs/project-settings.md) defines the exact snapshot and candidate validation. A new file in a PR cannot change that review's scope or prove its own validity.

Before revisiting the [explicit opt-in](../specs/project-settings.md), check whether shared scripts solve the problem. Identify consumers that require a fixed JSON version and estimate their migration costs.

The [discovery experiment](https://github.com/gkzz/vee/pull/189) found no evidence of a recurring missed update. Keep the current pairs. Revisit [discovery](https://github.com/gkzz/vee/issues/182) after a missed review and [workspace association](https://github.com/gkzz/vee/issues/183) when known pairs cannot explain a shared lock.

### Comparison and report compatibility

Keep compatibility evidence with the [comparison specifications](../specs/README.md) and offline replay checks. Preserve the decisions on [root grouping](https://github.com/gkzz/vee/discussions/168), [scope](https://github.com/gkzz/vee/discussions/170#discussioncomment-20645901), [JSON v3](https://github.com/gkzz/vee/discussions/176#discussioncomment-20647767) and [expanded lock comparison](https://github.com/gkzz/vee/discussions/178). Check two configurations updating the same tool, partial failures and archived v1 and v2 reports. Preserve the package boundaries in [ADR 0015](adr/0015-go-package-layout.md). Look for repeated rules in fixtures before sharing code.

<a name="other-priorities"></a>

### Decision criteria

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

Use a real missed update to choose among these candidates. Require a reproducible fixture, clear matching rules and an agreed scope before adding support. Revisit the [limits](../usage/comparison-rules.md#what-vee-does-not-compare) before expanding lockfile coverage.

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
