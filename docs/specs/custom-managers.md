# Compare versions with custom managers

**Approved** in [Discussion #358](https://github.com/gkzz/vee/discussions/358#discussioncomment-20913857). [Issue #362](https://github.com/gkzz/vee/issues/362) tracks the specification work. This contract describes planned behavior. The current CLI rejects the new key.

## Configuration

Each rule needs a unique name, a file pattern and a version pattern. The example illustrates the proposed JSON spelling.

```json
{
  "customManagers": [
    {
      "name": "mise-cli",
      "filePattern": "^\\.github/workflows/ci\\.ya?ml$",
      "matchPattern": "uses:[ \\t]+jdx/mise-action@[^\\s]+[ \\t]*\\r?\\n[ \\t]+with:[ \\t]*\\r?\\n[ \\t]+version:[ \\t]*\"(?P<version>[0-9]+\\.[0-9]+\\.[0-9]+)\""
    }
  ]
}
```

This rule targets the two mise version inputs in [tari #10](https://github.com/gkzz/tari/pull/10). It does not match the Go version input or an unrelated workflow. The pattern depends on line order and quoting. It does not parse YAML.

- Match `filePattern` against the whole repository-relative Git path.
- Use Go regular expressions for both patterns.
- Search the contents of changed regular Git blobs for non-overlapping `matchPattern` matches.
- Each `matchPattern` must contain one named `version` capture.
- Read rules from the settings baseline and apply the same rules to both snapshots. CLI and Action settings precedence follows [project settings](project-settings.md).
- Run every applicable custom rule independently of array order. Keep built-in checks enabled according to their existing settings.

Invalid patterns, missing captures and duplicate rule names make the settings invalid. Validation must not scan repository files or execute repository code. Validation diagnostics, command interface and resource-limit values are not defined here.

## Compare observations

Group observations by rule name and repository-relative path. For each snapshot, preserve the count of every captured version. Ignore declaration order.

| Before | After | Observation |
| --- | --- | --- |
| `2026.12.6` × 2 | `2026.12.10` × 2 | The version distribution changed. |
| `2026.12.6` × 2 | `2026.12.6` × 1 | The observed count changed. Declaration identity is unknown. |
| `2026.12.6`, `2026.12.10` | `2026.12.10`, `2026.12.6` | No change. |
| No matches | No matches | No observation. |

Do not infer which declaration changed or guess the direction of an unfamiliar version change. Keep counts separate across rules. Two separate declarations can have the same path and version. Preserve rule identity and report built-in and custom findings with separate attribution and totals.

## Coverage

- Read only changed regular Git blobs selected by the rule.
- Distinguish a file addition or deletion from an existing file that no longer matches.
- When a file exists on both sides and some or all matches disappear, report incomplete coverage if a removal cannot be established. Formatting changes can make a declaration stop matching. Preserve confirmed observations from other paths and checks.
- Keep regex patterns, source lines and raw captured content out of diagnostics.
- If a symlink or an input limit prevents comparison, report incomplete coverage. Preserve confirmed observations.
- Apply resource bounds both per rule and across all custom rules. The limits and their failure diagnostics require a separate decision before implementation.

## Acceptance checks

- In staged and revision modes, match both mise version inputs in tari. Ignore the Go input, unrelated files and changes to the action tag alone.
- Show the same observations when rule order or declaration order changes.
- Keep two rules that match the same text separately attributed. Do not combine their counts into a unique-declaration total.
- Cover no matches, file addition and deletion, loss of all matches in a file that remains, malformed patterns, missing captures, duplicate names and symlinks.
- Preserve built-in results when custom rules overlap a path. Keep confirmed results when another rule or parser has incomplete coverage.
- Verify output and replay behavior under [the report contract](report-scope-v6.md). Reject unsupported report modes explicitly.

See the [Git snapshot contract](internal/staged/README.md) and [comparison contract](internal/diff/README.md) for package responsibilities.

## Open work

Field names, numeric resource limits and detailed failure behavior remain undecided. Resolve them in a linked Discussion before implementation. Configuration preview, including advisory overlap warnings, is tracked with [#316](https://github.com/gkzz/vee/issues/316) and [#365](https://github.com/gkzz/vee/issues/365). Reporting and replay are tracked by [#366](https://github.com/gkzz/vee/issues/366).
