# Compare versions with custom managers

**Approved** in [Discussion #358](https://github.com/gkzz/vee/discussions/358#discussioncomment-20913857) and [decision #374](https://github.com/gkzz/vee/discussions/374#discussioncomment-20916893).

[Local validation](project-settings.md#check-a-proposed-settings-file) checks `customManagers` in the current directory’s `.veerc.json`. It accepts an empty array or valid custom manager configurations without scanning candidate files.

When `vee diff` reads baseline settings, an empty array adds no checks. A nonempty array runs custom manager extraction in staged and revision comparisons with text output. JSON output is rejected whenever custom managers are configured, including when there are no changes. Custom manager results are not supported by JSON v6 replay until [#366](https://github.com/gkzz/vee/issues/366) is implemented.

## Configuration

A custom manager extracts versions from matching files. Each entry in the top-level `customManagers` array configures one custom manager. Every manager requires two string fields, a unique, nonempty `name` and a `filePattern` for paths. Regex custom managers also require the string field `matchPattern` for file contents.

**Approved** in [Discussion #385](https://github.com/gkzz/vee/discussions/385#discussioncomment-20930918). The optional string field `customType` selects the extraction method. It defaults to `"regex"`, the only supported type in the initial contract. Each type validates its own fields and extracts versions using the same validation rules. Validation must work without scanning candidate files.

This example sets `customType` explicitly. Omitting the field has the same effect. An empty string or `null` fails validation.

```json
{
  "customManagers": [
    {
      "name": "mise-cli",
      "customType": "regex",
      "filePattern": "^\\.github/workflows/ci\\.ya?ml$",
      "matchPattern": "uses:[ \\t]+jdx/mise-action@[^\\s]+[ \\t]*\\r?\\n[ \\t]+with:[ \\t]*\\r?\\n[ \\t]+version:[ \\t]*\"(?P<version>[0-9]+\\.[0-9]+\\.[0-9]+)\""
    }
  ]
}
```

This custom manager targets the two mise version inputs in [tari #10](https://github.com/gkzz/tari/pull/10). It does not match the Go version input or an unrelated workflow. The pattern depends on line order and quoting. It does not parse YAML.

- Match `filePattern` against the whole repository-relative Git path.
- Use Go regular expressions for both patterns.
- Search the contents of changed regular Git blobs for non-overlapping `matchPattern` matches.
- Each `matchPattern` must contain exactly one named `version` capture.
- Read custom manager configurations from the settings baseline and apply them to both snapshots. CLI and Action settings precedence follows [project settings](project-settings.md).
- Run each applicable custom manager independently of array order. Keep checks from built-in managers enabled according to their existing settings.
- Reject unknown fields, invalid patterns, missing or duplicate `version` captures, and duplicate custom manager names before scanning repository files. Settings validation follows [project settings](project-settings.md).
- Count each non-overlapping full match separately by manager, path and captured version. Identical captures count as separate occurrences. If a match has an empty or unmatched `version` group, mark that manager and path incomplete. Do not count it or infer a removal.

Validation must not scan repository files or execute repository code.

## Compare observations

Group observations by custom manager name and repository-relative path. For each snapshot, preserve the count of every captured version. Ignore declaration order.

| Before | After | Observation |
| --- | --- | --- |
| `2026.12.6` × 2 | `2026.12.10` × 2 | The version distribution changed. |
| `2026.12.6` × 2 | `2026.12.6` × 1 | The observed count changed. Declaration identity is unknown. |
| `2026.12.6`, `2026.12.10` | `2026.12.10`, `2026.12.6` | No change. |
| No matches | No matches | No observation. |

Do not infer which declaration changed or guess the direction of an unfamiliar version change. Keep counts separate across managers. Two separate declarations can have the same path and version. Preserve manager identity and report built-in and custom findings with separate attribution and totals.

### Partial match loss

The following example uses a regex custom manager that matches only quoted version values. The same file contains two declarations before and after.

```yaml
# Before
- version: "2026.12.6"
- version: "2026.12.7"

# After
- version: 2026.12.6
- version: "2026.12.10"
```

The first declaration no longer matches after its quotes are removed. The second remains a captured observation. Report incomplete coverage for this manager and path, and preserve the available version distributions. For example, if the same comparison changes `example.org/lib` in `go.mod` from `v1.0.0` to `v1.1.0`, keep that confirmed Go result in the output.

### Custom manager order

These two custom managers capture the same version text.

```json
[
  {
    "name": "node-first",
    "filePattern": "^mise\\.toml$",
    "matchPattern": "node = '(?P<version>[^']+)'"
  },
  {
    "name": "node-second",
    "filePattern": "^mise\\.toml$",
    "matchPattern": "node = '(?P<version>[^']+)'"
  }
]
```

For a `mise.toml` changing from `node = '24.24.0'` to `node = '24.25.0'`, swapping the two array entries produces the same observations. Each manager keeps its own before and after counts. Do not suppress either result or combine them into a unique-declaration count.

### Invalid patterns and symlinks

The named group in this custom manager’s `matchPattern` lacks a closing parenthesis.

```json
{
  "name": "broken",
  "filePattern": "^mise\\.toml$",
  "matchPattern": "(?P<version>"
}
```

Reject the configuration before scanning repository files. Do not execute or partially apply the other managers.

If `.github/workflows/ci.yml` is a symlink on either side, do not follow its target. Report incomplete coverage for the selected input and preserve findings from other regular files and checks.

### Match threshold

Start with an internal threshold of 10,000 full matches per custom manager, file and snapshot in staged and revision modes. Count full matches before inspecting captures. If either snapshot has a 10,001st match, skip that manager for that path and report incomplete coverage. Do not report count changes from truncated results. Keep the threshold out of user configuration.

## Coverage

- Read only changed regular Git blobs selected by the manager.
- Distinguish a file addition or deletion from an existing file that no longer matches.
- When a file exists on both sides and some or all matches disappear, report incomplete coverage if a removal cannot be established. Formatting changes can make a declaration stop matching. Preserve confirmed observations from other paths and checks.
- Keep regex patterns, source lines and raw captured content out of diagnostics.
- If a symlink or an input limit prevents comparison, report incomplete coverage. Preserve confirmed observations.
- Apply the [match threshold](#match-threshold) separately to each custom manager, file and snapshot. A separate cumulative scan budget across managers, files and snapshots is required before release. Custom manager order must not determine which findings survive. Prefer a preflight check where possible.

The current implementation checks Git object sizes before reading custom inputs. Both comparison modes apply the [1 MiB per-blob limit](git-snapshot.md#staged-resource-limits) to custom managers. Before reading either snapshot for a custom path, staged comparisons check that the distinct blobs for that path fit together in the remaining manifest budget. Skipping the path at this check consumes no manifest bytes. If an input exceeds either limit, skip that path for custom managers and report incomplete coverage. Existing hard limits on Git reads still apply.

## Acceptance checks

- Compare the [configuration example](#configuration) with an otherwise identical manager that omits `customType`. Both must pass validation and produce identical observations on the same inputs.
- Reject non-string values such as `"customType": 1`, unsupported type names, unknown fields and missing `matchPattern` before scanning files. Reject duplicate names even when only one manager specifies its type.
- Test 9,999, 10,000 and 10,001 matches in both modes. Include overflow on just one side and reverse two overlapping managers when only one exceeds the threshold.
- Check an empty capture (`(?P<version>[0-9]*)` on empty input) and an unmatched group (`v(?P<version>[0-9]+)?` on `v`). Both leave coverage incomplete.
- In staged and revision modes, match both mise version inputs in tari. Ignore the Go input, unrelated files and changes to the action tag alone.
- With two managers matching the same text, reverse their order and verify identical, separately attributed results.
- Change a quoted version declaration to unquoted text while another declaration or built-in check has a confirmed change. Report the possible match loss and preserve the confirmed result.
- Keep two managers that match the same text separately attributed. Do not combine their counts into a unique-declaration total.
- Cover no matches, file addition and deletion, partial and total match loss in a file that remains, malformed patterns, missing captures, duplicate names and symlinks.
- Reject an invalid regular expression before scanning files. Do not follow a symlink selected by a manager. Report incomplete coverage for that input and preserve findings from other checks.
- Preserve built-in results when custom managers overlap a path. Keep confirmed results when another manager or parser has incomplete coverage.
- Verify text output in staged and revision modes. Reject JSON explicitly when custom managers are configured, including empty comparison results. JSON v6 replay support remains tracked by [#366](https://github.com/gkzz/vee/issues/366).
- Benchmark these acceptance cases and a shared blob scanned by many managers under [#375](https://github.com/gkzz/vee/issues/375). Enforce the approved cumulative budget under [#376](https://github.com/gkzz/vee/issues/376).

See the [Git snapshot contract](internal/staged/README.md) and [comparison contract](internal/diff/README.md) for package responsibilities.

## Open work

The cumulative scan budget and any separate caps on the number of custom managers or the size of patterns remain undecided. Decide them in a follow-up Specs Discussion using the #375 measurements before implementing enforcement in #376. Configuration preview, including advisory overlap warnings, is tracked with [#316](https://github.com/gkzz/vee/issues/316) and [#365](https://github.com/gkzz/vee/issues/365). Reporting and replay are tracked by [#366](https://github.com/gkzz/vee/issues/366).
