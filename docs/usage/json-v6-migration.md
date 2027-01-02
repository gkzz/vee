# Migrate to JSON v6

This guide describes the planned public cutover in [ADR 0024](../development/adr/0024-json-v6.md) and [issue #317](https://github.com/gkzz/vee/issues/317). The public CLI on `main` currently writes v1–v5 and replays v1–v5. Older releases may support fewer versions. Candidate implementation and tests do not change a published release. Until release notes announce the cutover, use the current [JSON documentation](outputs.md#json-output).

The cutover is a one-time breaking change to the offline replay behavior available since [v0.0.1](https://github.com/gkzz/vee/releases/tag/v0.0.1). After the release boundary, public vee readers accept JSON v6 only. They reject v1–v5 and unknown versions. vee will provide no converter.

## Prepare consumers

Before upgrading, find saved reports, scripts that read JSON, direct library consumers, pinned Actions, and jobs that exchange reports between different vee versions. Update each consumer for the [v6 report contract](../specs/show.md#json-v6-replay).

The `scope.checks` array lists each of the eight initial checks exactly once, even when disabled. Checks added later appear only when enabled. If a later check is absent, you cannot tell whether the writer supports it.

Select only entries with `enabled: true` and identify each check by its `manager` and `kind`. Count ordinary rows in `changes` and updates inside `groups[].updates` separately. A group is not itself an update.

When the custom check is enabled, count `customChanges` separately from built-in changes and grouped updates. The field is omitted when there is no custom scope. The array is empty only when none of the enabled managers report changes. Keep custom and built-in totals separate.

After validating the report, use `jq` to count ordinary changes, grouped updates and custom changes separately. This example rejects incomplete reports and other schema versions before counting.

```sh
jq -e '
  if .schemaVersion == 6 and .complete == true then
    {
      changes: (.changes | length),
      grouped_updates: ([.groups[]?.updates[]?] | length),
      custom_changes: (if has("customChanges") then (.customChanges | length) else null end)
    }
  else
    error("Expected a complete JSON v6 report")
  end
' report-v6.json
```

`custom_changes` is `null` when custom scope is absent and `0` when custom managers are enabled but no changes are found. This distinction preserves coverage information.

Upgrade the CLI, Action pins, and any supplied `vee-path` executable together across CI jobs. A v6 report needs a v6 reader. A v1–v5 archive needs a compatible older reader. Mixed-version jobs cannot replay each other's reports across the cutover.

Keep an older compatible executable available for archives you still need to read. For example, use the preserved reader for an old report and the new release for new comparisons.

```sh
# Replay an archived report with its compatible older reader.
/opt/vee/compatible-old-reader show archive/report.json

# Write and replay a v6 report with the new release.
vee diff origin/main...HEAD --json > report-v6.json
vee show report-v6.json
```

Keep `/opt/vee/compatible-old-reader` for archived v1–v5 reports it supports. Use the same new vee release for `vee diff` and `vee show` when working with v6 reports. Pin the matching vee-diff Action revision in CI.

## Verify the switch

Before relying on the new release, check that scripts handle the v6 scope and grouped updates, that CLI output and `vee show` agree, and that Action logs and job summaries show the same result. Test complete, empty, and incomplete reports. Keep the exit status and diagnostics in automation, and do not report a total for an incomplete comparison.

The public reader and writer switch together at the announced release boundary. Candidate results and pre-release binaries are not evidence that a published release has switched. See the [v6 migration checks](../specs/report-scope-v6.md#migration-checks) for the verification plan.
