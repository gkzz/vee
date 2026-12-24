# Using vee

Follow the [Quick Start](../README.md#quick-start) to install from source and review staged changes. If you have a release archive, extract it for your OS and architecture and put the `vee` binary (`vee.exe` on Windows) on `PATH`. Run `vee --help` to check the installation.

## Read a change

For example, staging a textlint upgrade in `package.json` produces this output.

```text
package.json
  ↑ devDependencies:textlint  15.8.0 → 16.1.4

1 changed requirement
```

`No dependency changes.` means no changes within the selected scope. For example, a lockfile edit alone produces this message with the default declaration comparison. See the [supported inputs](specs/README.md#comparison-contracts) and [non-goals](non-goals.md).

## Compare a pull request

From the PR branch, compare its tip with the merge base of that branch and `origin/main`.

```sh
vee diff origin/main...HEAD
```

Replace `origin/main` with your local reference to the base branch. In CI, provide both commits and enough history to find a unique merge base. If history is missing, deepen the checkout before retrying. See [accepted revisions](specs/revision-diff.md#acceptance-criteria).

## Choose the mise scope

Run `vee diff --help` for the flag combinations. Use the [minimum version option](specs/mise.md#minimum-required-mise-version) to include changes to mise itself. Choose a [lockfile scope](specs/mise-lock.md#root-level-grouping) to compare recorded versions alongside requests.

```sh
# Include the minimum required mise version.
vee diff --staged --mise-min-version

# Include the fixed pair under .config/mise/.
vee diff origin/main...HEAD --mise-lock

# Also include the root pair.
vee diff origin/main...HEAD --mise-lock-expanded
```

## Use project settings

To share a scope, commit a root [`.veerc.json`](specs/project-settings.md#input-and-selection) and pass `--config`. See the [examples and flag precedence](specs/project-settings.md#precedence-and-examples).

### Check a proposed settings file

A PR comparison uses settings from the merge base. To check the proposed settings, check out the candidate commit and use it as both endpoints.

```sh
vee diff HEAD...HEAD --config --json
```

Expect a complete report with no changes. A missing file also passes. Check that the commit contains the file you intended to test. Then review the actual PR range separately.

If invalid baseline settings block a repair, omit `--config` and select the intended scope explicitly. For example, use `vee diff --staged --mise-min-version --mise-lock-expanded` for both features. Check the repair commit as above.

## Read a saved report

Use this example in a CI script to preserve the comparison status. A failed comparison can leave an empty file. An incomplete comparison can still contain confirmed changes.

```sh
status=0
vee diff origin/main...HEAD --mise-lock --json > report.json || status=$?
if [ -s report.json ]; then
  vee show report.json || exit 1
fi
exit "$status"
```

For standard input, use `vee show - < report.json`. Run `vee show --help` for the input syntax. See [replay behavior](specs/show.md) and [exit codes](specs/cli.md#output-and-exit-status).

Before counting updates, check `schemaVersion`, `complete` and `diagnostics`. Include grouped updates from `miseLock.updates` in [v2](specs/mise-lock.md) or `misePairs[].updates` in [v3](specs/mise-lock.md#json-v3). Counting only `changes` misses those updates.

To find declaration downgrades in a complete staged comparison, use `jq` with the default scope.

```sh
report=$(vee diff --staged --json) &&
  printf '%s\n' "$report" | jq '.changes[] | select(.versionChange == "downgrade")'
```

## Run before committing

To block commits when the comparison fails or is incomplete, add this command to an executable pre-commit hook. If you already use a hook, keep its other checks.

```sh
vee diff --staged || exit 1
```

A complete comparison allows downgrades. Keep vulnerability scanning and policy checks separate.

## Migrate older scripts

The [previous review engine](https://github.com/gkzz/vee/tree/archive/review-engine-v1) provided `review`, `sync` and `evidence`. Use the Quick Start command for local inspection. For scripts, follow the [JSON v1 migration guide](specs/staged-diff.md#breaking-changes-and-migration) and [settings compatibility checks](specs/project-settings.md#compatibility-and-acceptance).
