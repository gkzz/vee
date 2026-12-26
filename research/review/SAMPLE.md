# How often did the review level affect the next step?

| View | What the reviewer sees |
|---|---|
| A | Current report text and diagnostics |
| B | A plus the comparison scope and any open checks |
| C | Confirmation for no changes, Summary for confirmed changes, or Attention whenever checks remain |

## One input, three views

The [dotfiles #104 fixture](cases/dotfiles-104.json) reconstructs a
calibration case outside the 12-PR sample. No declarations changed.
Two pnpm files changed outside the comparison. B and C both name them.

**A**

```text
No dependency changes.
```

**B**

```text
No dependency changes.
Scope: Go, npm and mise declarations
Open: outside comparison: pnpm-lock.yaml; outside comparison: pnpm-workspace.yaml
```

**C**

```text
Attention — Go, npm and mise declarations
No changes within the comparison.
Check: outside comparison: pnpm-lock.yaml
Check: outside comparison: pnpm-workspace.yaml
```

## Results for views B and C

In [#231](https://github.com/gkzz/vee/issues/231), `--mise-min-version`
alone exposed three updates without increasing Attention. We replayed
the same 12 PRs under four scopes.

| Scope | Confirmation | Summary | Attention |
|---|---:|---:|---:|
| Default declarations | 4 (33%) | 0 | 8 (67%) |
| `--mise-min-version` only | 1 (8%) | 3 (25%) | 8 (67%) |
| `--mise-lock-expanded` only | 1 (8%) | 0 | 11 (92%) |
| Both flags | 1 (8%) | 0 | 11 (92%) |

## Default results in merge order

Counts cover confirmed declarations. The gap column shows what the
prototype flagged. The last two columns record requests for further
investigation. A stop applies only to the stated scope.

| dotfiles PR | Update | Count | Flagged gap | C | Follow up B | Follow up C |
|---|---|---:|---|---|---|---|
| 108 | uv | 1 | mise.lock | Attention | Yes | Yes |
| 115 | mise minimum | 0 | None | Confirmation | No | No |
| 116 | pnpm | 1 | mise.lock | Attention | Yes | Yes |
| 117 | uv | 1 | mise.lock | Attention | Yes | Yes |
| 118 | Codex | 1 | mise.lock | Attention | Yes | Yes |
| 119 | GitHub CLI extension pin | 0 | None | Confirmation | No | No |
| 103 | textlint preset | 1 | pnpm-lock.yaml | Attention | Yes | Yes |
| 121 | mise minimum | 0 | None | Confirmation | No | No |
| 143 | mise minimum | 0 | None | Confirmation | No | No |
| 144 | Go | 1 | mise.lock | Attention | Yes | Yes |
| 145 | Python and uv | 2 | mise.lock | Attention | Yes | Yes |
| 146 | Codex | 1 | mise.lock | Attention | Yes | Yes |

All eight PRs with visible changes also touched a lockfile outside the default
comparison. This explains the lack of Summary rows. All four stops
involved edits outside the declared scope.

Only PRs 115, 121 and 143 changed levels. Each changed `mise.toml` and
`mise.env` while leaving `mise.lock` untouched. The `--mise-min-version` flag
alone produced Summary. Expanded lock comparison checked the paired
lock and produced Attention even without a lock edit. With both flags,
Attention still showed the confirmed version change.

Both profiles with expanded locks reported `miseLockIncomplete` ten times.
[Inspection of the files](https://github.com/gkzz/vee/issues/228) found
no `lockfile_version` or tool `specifiers`. PR 103 kept the pnpm gap.
PR 119 remained outside all four comparisons.

## What the decisions tell us

Two independent agents saw anonymous default reports in the same order.
One saw B on odd rows and C on even rows. The other saw the reverse.
Each recorded a decision, reason and next check before seeing the diff.
Both requested release notes for all eight follow-ups. One also requested
lockfile inspection on all eight across both views.

Two fresh agents repeated the alternating assignment with only
`--mise-min-version`. Each saw one view per PR before seeing any outcomes.

| Scope | Follow up with B | Follow up with C | Decisions differed |
|---|---:|---:|---:|
| Default | 8/12 | 8/12 | 0/12 |
| Minimum version only | 10/12 | 9/12 | 3/12 |

For PRs 115 and 121, the B reviewer requested a follow-up and the C
reviewer stopped. For PR 143,
the decisions reversed. The same agent stopped on all three because the
version change was clear. The other wanted the rationale for raising
the version floor. We cannot attribute the difference to the presentation.

The agents proposed checks. We did not measure their necessity, time,
maintainer behavior or decisions with expanded locks. These merged
updates from one repository cannot establish how common malformed inputs
are in CI. Keep this replay separate from the prospective
[#228 pilot](README.md#consecutive-trials).

## Priorities for the pilot

| Frequency | Impact on decisions | Action |
|---|---|---|
| High | High | Address first |
| High | Low | Reconsider the value of extra output |
| Low | High | Guard against incorrect stops |
| Low | Low | Defer |

Record the target of each follow-up, what it revealed and which checks
reviewers could skip. Count missed edits as well as changes in decisions.

## Replay offline

Use a local [dotfiles checkout](https://github.com/gkzz/dotfiles/commit/e06017cecd1bcbd39df41e4499423a7fc5d638b7),
Bash, Git, tar, jq and Go with cached modules. The original run used vee
`7dfc1bb` for both binaries. The replay builds both from a temporary
archive of main commit `22895d070888fbb0bf48e9abe5a009c9931b0061`.
Only research/pnpm differs from the original revision. The replay fails
if the local clone lacks that commit. From the vee root run

```sh
make -s -C research/review sample REPO=/path/to/dotfiles > /tmp/review.jsonl
jq -r '[.profile, (.C // "Unavailable" | split(" ")[0])] | @tsv' /tmp/review.jsonl | sort | uniq -c
make -s -C research/review test-sample REPO=/path/to/dotfiles
```

The script selects the last 12 first-parent commits by renovate[bot]
through `e06017c`. It compares each with its first parent, includes both
paths of renames and supplies no manual checks. Each PR produces four JSON
lines with its commit, profile, input and views B and C. The profiles are
`default`, `min-version`, `lock-expanded` and `expanded` (both flags).
A missing report produces an error row. The replay does not regenerate
agent decisions. The optional `test-sample` target checks the selected
commits and counts, then compares two runs byte for byte.
