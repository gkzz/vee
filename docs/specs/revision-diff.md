# Compare dependency declarations across local Git revisions

**Approved** · [Discussion #95](https://github.com/gkzz/vee/discussions/95)

Run `vee diff A...B [--json] [--mise-task-tools] [--mise-min-version] [--mise-lock|--mise-lock-expanded]` to compare dependency declarations in the unique best common ancestor of A and B with those in B. Add `--config` to apply settings from that merge base to both snapshots. Without it, comparison behavior stays unchanged. Text is the default. The [CLI conventions](cli.md) also allow `--json` before the range. See the [approved shared report contract](staged-diff.md), including matching, JSON v1, diagnostics and exit status, and the [project settings contract](project-settings.md). [Task comparison](mise-task-tools.md) selects JSON v5. Otherwise, [mise lock grouping](mise-lock.md) opts into JSON v2, v3 or v4 according to the selected scope. Repeat `--mise-lock-dir DIR` with `--mise-lock-expanded` for [explicit directories](mise-lock.md#explicit-directories).

The report covers Go `require` entries in `go.mod`, [npm declarations in package.json](package-json.md), and the approved [mise declarations](mise.md).

## Acceptance criteria

- Accept HEAD, local branches, locally stored remote-tracking branches and full commit IDs. Exclude tags, short IDs and revision expressions. Require both endpoints. Invalid syntax, extra operands and combining a range with `--staged` print an error and usage on stderr and return 2.
- Resolve branch names even when they look like full commit IDs. If a branch and a full ID identify different commits, report ambiguity and return 1.
- In a shallow clone, distinguish a true root from a cut in history. A separate root merged into one branch does not by itself prevent comparison.
- Resolve each endpoint once. Read only committed trees using those IDs. Ignore the index, conflicts and working tree. Do not recheck refs, fetch objects, contact providers, write repository data or run policy checks.
- If only A upgrades X and only B upgrades Y and downgrades Z, report Y and Z in both formats. Comparing a commit with itself yields a complete empty report.
- Apply the [shared comparison rules](staged-diff.md) for file correspondence, declaration matching, classification, ordering, diagnostics and output. JSON has no commit metadata. Return 0 for complete results. For incomplete correspondence keep confirmed changes and return 1.
- If an endpoint cannot resolve, the history cannot establish a unique merge base, or a Git read, parse or encoding fails, leave stdout empty, explain the failure on stderr and return 1.
- Suggest how to restore missing history or select endpoints with a unique base.
