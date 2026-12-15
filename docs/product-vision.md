# Product vision

**Know before you upgrade.**

Explore dependency updates and understand their impact, right from your terminal.

A maintainer can start with a pull request or a change they made by hand. In either case, the first question is the same. Which dependencies would change, and from which versions to which?

The examples below illustrate the proposed workflow. See the [README](../README.md#use) for the current staged Go review.

## Compare a local change

After staging a Go update, run `vee diff --staged` to compare HEAD with the index. Spot an unexpected downgrade before committing.

```text
Dependency changes in go.mod

  ↑ golang.org/x/mod    v0.42.0 → v0.43.0
  ↓ golang.org/x/tools  v0.40.0 → v0.39.0
```

These illustrative rows describe declarations in one file. They tell you which change to investigate. They cannot establish which versions a build selects or whether the upgrade is safe.

The same view should help you inspect a branch with `vee diff main...HEAD`. Both comparisons should work with local Git data alone, without a configuration file, network access or a vulnerability database.

## Choose a pull request

Imagine reviewing three Renovate proposals in a local checkout of `gkzz/dotfiles`. Run `vee list` to ask GitHub for open updates without looking up a Dashboard issue number.

```text
PR     Dependency    Current    Proposed    Checks
#100   textlint      15.8.0     16.1.4      failed
#101   glob          14.0.6     14.0.7      passed
#104   glob          14.0.6     15.0.0      passed
```

In this illustrative example, `vee diff 100` identifies the failed check. Once vee can read the pnpm lockfile, it can also show that the textlint upgrade lowers the version of glob. Check the CI logs to establish why the check failed.

Compare `vee diff 101` and `vee diff 104` to see what else changes with the patch and major updates. If you choose the patch, use GitHub or `gh` to merge it.

The PR number selects a GitHub lookup. The comparison uses local Git objects. If a commit is missing, explain what the developer needs to fetch. Leave the checkout untouched.

## Keep the workflow small

- Read files and report changes. Leave installation, updates, PR comments and publication to other tools.
- Keep each invocation independent. Avoid persistent caches, background jobs and database freshness rules.
- Leave private registry integration and package lookups out of the new workflow. Use existing CI results for vulnerability checks. Show missing results as unknown.
- Let developers decide. Keep policy decisions and existing OSV permissions in `vee review`.

## Bring discovery into vee

Maintaining two CLIs means maintaining two sets of tests, releases and documentation for one task. Bring the parts of [renodash](https://github.com/gkzz/renodash) that help select a PR into vee. Leave Dashboard edits and GitHub Actions summaries out.

The [roadmap](roadmap.md#planned-milestones) puts local comparison first. Before archiving renodash publicly, compare the two tools on the same updates and document how to switch.
