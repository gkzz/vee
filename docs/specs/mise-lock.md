# Group requested and locked mise versions

**Approved** in [Discussion #160](https://github.com/gkzz/vee/discussions/160#discussioncomment-20569524) and [Discussion #163](https://github.com/gkzz/vee/discussions/163).

Use `--mise-lock` once before or after the target in either [diff mode](cli.md). It works with `--json` and `--mise-min-version`. Without it, keep declaration comparisons and JSON v1 unchanged.

## Scope and matching

Check the fixed pair `.config/mise/config.toml` and `.config/mise/mise.lock` when either changes. Read both sides from the same Git snapshots, including unchanged files. Apply staged limits and revalidation to the lockfile too. Do not discover configurations, resolve versions or read working tree files.

Use the [mise tool rules](mise.md#tool-tables) to extract requests. Only group tools declared on both sides. For each snapshot, accept lockfile format 1 or 4 independently. Other formats make the comparison incomplete. Match the decoded tool key exactly. Require exactly one entry whose `specifiers` array contains the exact requested string. Require a string locked version and the same backend on both sides. Ignore unrelated entries. Never infer dependency relationships.

For each candidate matching the key and request, accept absent options or an empty TOML `options` table. Nonempty tables and all other values make that tool match incomplete, even if another candidate has no options. This tightens format 1 matching, which ignored options in earlier builds. Keep confirmed declarations and other groups, explain the gap, omit the total and exit 1.

A format transition or provenance change alone counts as zero updates. A simultaneous version change still counts once.

| Evidence | Result |
| --- | --- |
| Both matches confirmed | Show both versions and count one tool update if either value changed. Count zero if neither changed. |
| Neither snapshot has a lockfile | Compare declarations and indicate that lock data is unavailable. This alone leaves the report complete. |
| One lockfile missing, missing or ambiguous entry, backend change or unsupported lock data | Mark incomplete, keep confirmed changes, report `miseLockIncomplete` and omit the total. |

Keep additions, removals and unpaired declaration changes in the regular report. Do not count a grouped change there again. In text, list regular and grouped tools under one file heading in tool name order. Show the recorded version ordering beside the request. Keep `min_version` separate. A Git read failure retains the existing fatal error behavior.

## Saved reports and acceptance checks

The opt-in JSON v2 report keeps the [v1 fields](staged-diff.md#json-v1) for ungrouped changes and diagnostics. It adds a required `miseLock` object with `path`, `status` and an `updates` array. Status is `available`, `unavailable` or `incomplete`. Each update records `name`, `requestedBefore`, `requestedAfter`, `lockedBefore`, `lockedAfter` and the requested `versionChange`. Use `unchanged` for a lock-only update. Keep the existing request classification for other updates. Sort by tool name. [Show](show.md) replays the report offline.

Test the Maestro joint update, Node lock-only update, ambiguous match and unrelated lock change from #160 in both modes. Check request-only changes, unchanged values, reversed snapshots, missing data and backend changes. Verify text, JSON, counts, exit codes, default compatibility and offline replay.
