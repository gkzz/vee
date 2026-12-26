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

In [#231](https://github.com/gkzz/vee/issues/231), two agents agreed on
whether to follow up on all 12 PRs. We found no decision advantage for
adaptive view C over view B with scope notes. Changing the comparison
scope changed three levels.

| Scope | Confirmation | Summary | Attention |
|---|---:|---:|---:|
| Default declarations | 4 (33%) | 0 | 8 (67%) |
| Also compare mise minimum and expanded locks | 1 (8%) | 0 | 11 (92%) |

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

With both mise options enabled, PRs 115, 121 and 143 each gained one
confirmed `min_version` change. Ten reports included
`miseLockIncomplete` (invalid or unsupported lockfile), including those
three PRs. The diagnostic alone cannot identify the cause. PR 103
retained the pnpm gap. PR 119 remained outside both comparisons.

## What the decisions tell us

Two independent agents saw anonymous default reports in the same order.
One saw B on odd rows and C on even rows. The other saw the reverse.
Each recorded a decision, reason and next check before seeing the diff.
Both requested release notes for all eight follow-ups. One also requested
lockfile inspection on all eight across both views.

The agents proposed checks. We did not measure their necessity, time,
maintainer behavior or decisions under expanded scope. These merged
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

Start by checking whether the seven mise lockfile prompts lead to useful
evidence. Count missed edits as well as changes in decisions.

## Replay offline

Use a local [dotfiles checkout](https://github.com/gkzz/dotfiles/commit/e06017cecd1bcbd39df41e4499423a7fc5d638b7),
Bash, Git, jq and Go with cached modules. The original run used vee
`7dfc1bb` for both binaries. From the vee root run

```sh
make -s -C research/review sample REPO=/path/to/dotfiles > /tmp/review.jsonl
jq -r '[.profile, (.C // "Unavailable" | split(" ")[0])] | @tsv' /tmp/review.jsonl | sort | uniq -c
```

The script selects the last 12 first-parent commits by renovate[bot]
through `e06017c`. It compares each with its first parent, includes both
paths of renames and supplies no manual checks. Each PR produces two JSON
lines with its commit, profile, input and views B and C. The expanded
profile adds `--mise-min-version --mise-lock-expanded`. A missing report
produces an error row. The replay does not regenerate agent decisions.
