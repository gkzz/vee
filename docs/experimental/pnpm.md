# Experimental pnpm review

**Experimental.** This feature can change or be removed in any release. Its results cover selected package roots and supported lockfile paths. They do not establish that an update is safe or that the full repository was compared.

## GitHub Actions

On a pull request opened by Renovate from the same repository, the Test workflow runs the non-blocking `vee-pnpm-experimental` job. It checks `package.json` and `pnpm-lock.yaml` in the repository root, `tests/` and `.github/actions/publish-worker/`. The regular vee job continues to compare declared dependencies in `package.json`.

Open the Test workflow run and look for the `vee-pnpm-experimental` job summary on the Summary page. The Action succeeds when it produces a report, even if coverage is `unavailable`. Setup errors and failures to run the comparison still fail the step.

The job log shows the input state and graph coverage together. For example, `pnpm: inputs=changed coverage=partial` means at least one selected input changed and some paths could not be compared. Counts appear only in the summary when enabled.

If the summary says “No applicable pnpm input pairs were found in selected locations,” coverage is `none`. The Action skipped graph comparison because it found no applicable pairs. This result cannot tell you whether dependencies changed.

When pairs exist, the summary reports whether selected inputs changed and whether dependency graph coverage is complete, partial or unavailable. Read both results together. If only `package.json` changes in a selected pair, the summary still reports an input change. With `pnpm-lock.yaml` unchanged, that edit adds no resolved version changes to the counts.

 Incomplete coverage means the summary cannot account for every path. Review the Git diff for the affected manifests and lockfiles.

Counts are hidden by default. The action accepts `show-counts: 'true'` to show matched version changes after a blind review. Counts cover matched paths only when coverage is partial. The workflow does not enable this input.

## Run the comparison locally

Starting the Test workflow manually skips this job. To check a pull request locally, run the following commands from a trusted vee checkout with Git, make and Go 1.26 or later. The first command downloads the Go dependencies if needed.

```sh
make -C research/pnpm/summary deps
make -s -C research/pnpm summary REPO="$PWD" \
  BASE="$(git rev-parse origin/main)" HEAD_SHA="$(git rev-parse HEAD)" \
  SHOW_COUNTS=false
```

This example checks the current branch against `origin/main` in vee. To reproduce a specific run, set `REPO` to the absolute path of the repository under review and use the full base and head commit IDs from the pull request event. Both commits and their shared history must be available locally.

The local command prints the summary and returns a failure status for unavailable coverage. The Action accepts a completed report with that outcome.

## Scope and limitations

The experiment reads local Git blobs at the merge base and pull request head. It does not install dependencies from the reviewed project. It assumes independent package roots with one local importer in each lockfile. It does not infer workspace membership.

The graph comparison supports one YAML document, lockfile format 9.0 and one importer. Ambiguous references, missing snapshots, unsupported files and path changes can leave coverage gaps. Counts describe matched paths and are not package totals. The graph comparison does not analyze individual declarations in `package.json`, package metadata, override matching, platform filtering or security.

See the [selected roots contract](../specs/pnpm-roots.md) for input selection and coverage rules. The experimental Action does not change the supported vee CLI contract.

## Local research tools

The prototype and private trial tools in [`research/pnpm`](../../research/pnpm/README.md) support offline fixtures, historical calibration and separate dependency-policy studies. Their reports can contain private paths and dependency details. Keep those reports local and do not pass them to `vee show`.

For reproducibility evidence, see the [migration baseline](../../research/pnpm/testdata/traversal/README.md) and [two-document evaluation](../../research/pnpm/testdata/documents/README.md). For regression checks, see [pnpm research checks](../development/testing.md#pnpm-research-checks).
