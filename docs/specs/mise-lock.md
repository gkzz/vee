# Group requested and locked mise versions

**Approved** in [Discussion #160](https://github.com/gkzz/vee/discussions/160#discussioncomment-20569524) and [Discussion #163](https://github.com/gkzz/vee/discussions/163).

The version selection and legacy replay rules here apply until the [v6 switch](report-scope-v6.md#migration-checks). See [v6 replay](show.md#json-v6-replay) for the mapping after migration.

Use `--mise-lock` once before or after the target in either [diff mode](cli.md). It works with `--json` and `--mise-min-version`. With [task checks](mise-task-tools.md#json-v5), JSON v5 takes precedence over the lock-based versions below. Compare `min_version` when the caller passes `--mise-min-version` or opts into settings with `minVersion.enabled` set to true in [project settings](project-settings.md).

## Scope and matching

Check the fixed pair `.config/mise/config.toml` and `.config/mise/mise.lock` when either changes. Both the fixed and expanded scopes include this pair. Read both sides from the same Git snapshots, including unchanged files. Apply staged limits and revalidation to the lockfile too. Do not discover configurations, resolve versions or read working tree files.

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

## Root-level grouping

**Approved** in [Discussion #168](https://github.com/gkzz/vee/discussions/168#discussioncomment-20631302). [Discussion #170](https://github.com/gkzz/vee/discussions/170#discussioncomment-20645901) approved scope selection and compatibility. [Discussion #178](https://github.com/gkzz/vee/discussions/178) approved `--mise-lock-expanded`. See the [JSON v3 contract](#json-v3).

Both `--config` and `--config-path PATH` can enable expanded scope from baseline settings. `--mise-lock` alone continues to group only the fixed pair above. Callers explicitly select expanded scope independently of text or JSON output. Use the same scope in both diff modes. For a given scope and options, keep the JSON format predictable even when no matching files change.

Use `--mise-lock-expanded` once before or after the target in either diff mode to include all three combinations below. Keep text as the default and allow `--mise-min-version` independently. Without task checks, use JSON v1 without lock comparison, v2 for the fixed-pair scope and v3 for expanded scope without [explicit directories](#explicit-directories), including empty results. The effective scope determines the version. See [project settings](project-settings.md).

Reject both lock flags together in either order before accessing Git. Follow the [CLI conventions](cli.md) for repeated flags and explicit boolean values. Return exit code 2, empty stdout and one usage message on stderr for invalid arguments. List the supported pairs in `vee diff --help`. Treat future scope changes as separate compatibility decisions.

Compare each affected pair independently. Apply the [matching rules](#scope-and-matching) to each pair.

| Configuration | Lockfile |
| --- | --- |
| `.config/mise/config.toml` | `.config/mise/mise.lock` |
| `mise.toml` | `mise.lock` |
| `.mise.toml` | `mise.lock` |

When either file changes, read its counterpart from each Git snapshot, even if that counterpart did not change. If both root configurations exist in either snapshot of an affected root pair, report ambiguity. Do not infer precedence or group across file moves.

Identify updates by configuration path and tool key. Count a joint request and lock change once within a pair. Count the same tool changing in two pairs twice.

- If neither snapshot has a lockfile, compare declarations alone.
- If only one snapshot has a lockfile or a changed lockfile has no corresponding configuration, mark the comparison incomplete.
- For any incomplete comparison, identify the affected paths, preserve confirmed changes and groups across all pairs, omit the report total and exit 1.

### JSON v3

**Approved** in [Discussion #176](https://github.com/gkzz/vee/discussions/176#discussioncomment-20647767). Ship [offline replay](show.md) before enabling expanded output. Existing commands keep JSON v1 and v2 behavior. Direct consumers must check the version before counting.

Use `schemaVersion: 3` for expanded JSON without explicit directories, independent of the lockfile format. Keep `complete`, `changes` and `diagnostics`. Replace `miseLock` with a required `misePairs` array. Use an empty array when no pair is affected. Sort entries by `lockPath`, each entry's `configPaths` lexically and its `updates` by tool name.

- Each affected lock path has one entry. Use the path combinations above. With one configuration, set `status` to `available` for a confirmed pair or `unavailable` if both snapshots lack the lock. Unavailable pairs have no groups.
- Use `incomplete` for a missing lock on one side or a failed match. Keep confirmed updates. Every incomplete pair needs a diagnostic identifying an affected path. A diagnostic about `min_version` alone cannot explain a failed tool comparison. When replaying an incomplete pair with no updates, show the lock path and all recorded configuration paths.
- For an orphan lock use no configuration paths. For ambiguous root configurations list both paths. Both cases require incomplete status and no updates. For moves keep confirmed declarations and identify the old and new paths separately in diagnostics.

Each update has a tool `name` and two objects, `requested` and `locked`. Each object has string fields `before` and `after` and a boolean `changed`. Set it to true exactly when the strings differ. Omit unchanged tools. Count a request-only, lock-only or joint update once per configuration and tool. Keep grouped tools out of ordinary changes. Do not infer version ordering.

Reject duplicate paths or groups, invalid path combinations, double counting and inconsistent flags, statuses, diagnostics or completeness. Keep diagnostics from unrelated managers. Verify replay of two independent Node updates and a partial failure that preserves one update and omits the total.

Test both diff modes in both directions. Cover empty results, lock-only changes, moves, ambiguity, missing locks and partial failures. Check paths, counts, diagnostics and exit codes against offline replay without a checkout or project settings. Check archived reports and direct JSON consumers for silent omissions. Check the [compatibility criteria](../development/testing.md#multi-pair-report-compatibility) with old and new readers. Use formats 1 and 4 for successful grouping. Expect incomplete comparisons for [dotfiles #118 and #121](../development/testing.md#historical-replay-with-format-4-support) because their lockfiles lack version metadata.

Keep external validation read-only and leave Renovate policies unchanged. The trial in #163 remains independent. This extension excludes support for unversioned lockfiles, nested pair discovery, local overrides and distribution checksums.

## Explicit directories

**Approved** in [Discussion #275](https://github.com/gkzz/vee/discussions/275#discussioncomment-20795648).
[Track implementation and verification](https://github.com/gkzz/vee/issues/276).

In either diff mode, repeat `--mise-lock-dir` alongside `--mise-lock-expanded` to add repository-relative directories to the fixed and root pairs. These directories replace any list in [project settings](project-settings.md#check-selection).

```sh
vee diff main...HEAD --mise-lock-expanded --mise-lock-dir .config/flutter --mise-lock-dir .config/android
```

Use slash-separated subdirectories. Allow one trailing slash. Reject empty components, absolute paths, dot and parent components, leading hyphens, backslashes, colons and control characters. Deduplicate identical selections. Apply the same selection to both Git snapshots. When either file changes, read both sides of the adjacent pair. Pair `mise.toml` or `.mise.toml` only with `mise.lock` in that directory. Treat competing configurations as ambiguous. Never follow symlinks, run mise, search parent directories or discover directories recursively.

Apply the [existing matching rules](#scope-and-matching) independently. Count each configuration path and tool once, including when both the request and the locked version change. Keep the same tool in different environments separate. If a selected directory is absent from both snapshots, diagnose the possible typo. Preserve confirmed changes on incomplete comparisons, explain the gaps and omit the total.

### Saved scope and acceptance checks

Use [JSON v5](mise-task-tools.md#json-v5) with task checks. Otherwise, use JSON v4 when callers select directories, even for zero changes. Keep the v3 fields and require a nonempty `miseLockDirs` array of unique, sorted repository-relative directories. Omit trailing slashes. Keep `misePairs` ordered by lock path. Allow nested pairs only for listed directories. If the caller selects `.config/mise`, consider the fixed `config.toml` and adjacent mise configurations together for the same lock. Show the scope in text and preserve it and the diagnostics through [offline replay](show.md). Keep the v1 through v3 contracts unchanged.

Test both diff modes in both directions with formats 1 and 4. Replay from a file and stdin. Check stable ordering, counts, diagnostics and exit codes. Cover missing locks on one or both sides, ambiguity, moves, deletions and partial failures.

| Case | Expected result |
| --- | --- |
| Selected pairs unchanged | Complete comparison with visible scope and zero changes |
| Only an unselected nested lock changes | Keep the selected scope visible and exclude that lock |
| Node request stays at 22 and the root or selected nested lock changes | One update for either lock alone and two for both |
| Flutter request and lock change together in [maestro-playground #77](https://github.com/gkzz/maestro-playground/pull/77) | One update from 3.50.0 to 3.50.1 with both values visible |

Verify a real lock-only Renovate update separately from the Node fixtures.
