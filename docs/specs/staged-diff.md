# Compare staged Go requirements

**Approved** · [Discussion #89](https://github.com/gkzz/vee/discussions/89) with the [clarification on completeness](https://github.com/gkzz/vee/discussions/89#discussioncomment-20425241).

Run `vee diff --staged` to compare Go `require` declarations in HEAD and the selected Git index. Follow the [Git snapshot rules](git-snapshot.md#implemented-contract), including alternate indexes and intent-to-add entries. Ignore unstaged edits. The command makes no network requests, installs no packages, writes nothing to the repository and runs no review policy.

## Acceptance criteria

- Group terminal output by manifest path. Sort paths and modules in ascending order. Count each changed declaration once.
- Show `+` or `-` and the available version only when the opposite declaration is absent. For a version change show both strings. Use Go semantic version order for upgrades and downgrades. Label distinct strings with equal precedence or unknown ordering without assigning a direction.
- Follow [manifest correspondence](git-snapshot.md#manifest-correspondence). A unique move alone contributes no changes. Skip all transitions for ambiguous moves, changed module identities, nonregular manifests and paths where an ancestor prevents proving absence.
- A workspace, replacement or exclusion alone does not prevent declaration comparison. The result says nothing about build selection or upgrade safety.
- Recheck HEAD and relevant index entries before printing. Discard stale results and ask the developer to retry if the snapshot changes or the second read fails.

## Output and exit status

| Condition | Output | Exit |
| --- | --- | --- |
| Complete, including unknown ordering | Print changes and a total, or `No Go requirement changes.` | 0 |
| Incomplete correspondence or unverified absence | Mark stdout with `Comparison incomplete`, keep confirmed rows without a total and explain the limitation on stderr | 1 |
| Git read, manifest parse or revalidation failure | Print a diagnostic on stderr without a summary | 1 |
| Invalid arguments, including JSON or refs | Print usage on stderr | 2 |

An output failure returns 1. The [review policy](cli.md#default-policy-and-exit-status) remains unchanged.
