# How much detail helps a dependency reviewer?

[Decision #227](https://github.com/gkzz/vee/discussions/227#discussioncomment-20757885)
and [trial #228](https://github.com/gkzz/vee/issues/228) ask when reviewers can
stop investigating. This offline experiment uses the existing
[report reader and renderer](../../docs/specs/show.md). It does not change vee.

## Run one review

From the vee root, use the repository Go toolchain. No downloads or checkout
of the reviewed project are necessary.

```sh
make -s -C research/review test
make -s -C research/review review VIEW=C < research/review/cases/dotfiles-104.json
make -s -C research/review examples
```

Use the same private input for all three views. Keep it available for
inspection. The program reads stdin only. It never opens paths in the input.

| View | Presentation |
|---|---|
| A | Current report text and diagnostics |
| B | A plus a short note about scope and gaps |
| C | A one-line confirmation, a short summary or findings with checks |

Supply the original vee JSON object as `report`, a short `scope` from the
actual invocation, the full list of repository-relative `changedFiles`
for the same comparison and any outstanding reviewer `checks` as strings.
Use an empty array for a known empty list. Omit unavailable information.
A missing or null scope or file list means unknown coverage. Blank scope
and the word `unknown` also mean unknown coverage. Omit `checks` if the
reviewer supplied no extra questions.

Use each wrapper key once, with the exact spelling above. All views reject
duplicate or unrecognized keys, blank checks and invalid file entries
before printing any evidence. Use nonblank Git paths with forward slashes,
without absolute prefixes, empty components, `.`, `..` or NUL. A null
array element is invalid. An empty `changedFiles` array means the reviewer
confirmed that no files changed.
The wrapper belongs to this trial. Keep the source report separate for
`vee show`. Never use trial exit codes to gate a merge.

## Choose the level for C

1. **Confirmation** states the scope of an empty comparison in one line
   when no known gaps remain.
2. **Summary** describes declaration changes or grouped tool updates when
   no known gaps remain. Keep lock-only updates visible.
3. **Attention** takes priority. Show confirmed findings and checks for
   incomplete reports, unavailable lock data, unknown coverage, outstanding
   questions and recognized dependency files outside the comparison.

These are levels of detail. Reviewers judge intent and safety.

## Limits of the experiment

Use [saved reports](../../docs/specs/show.md) in v1, v2 or v3. View A
combines the original text and diagnostics on stdout for the reviewer.
View C shows a count and points to A above three changes. The cutoff
is an experimental choice. It does not affect the level.
A malformed report stops the trial. An incomplete report still renders
with an explicit notice even above the cutoff.

The trial recognizes changed files by basename at any depth. It flags
`pnpm-lock.yaml`, `pnpm-workspace.yaml`, `package-lock.json`, `yarn.lock` and
`go.sum`. A changed `mise.lock` needs a corresponding lock path in the
report. These checks use file names only. They cannot establish whether
a file edit affected dependency resolution.

The reviewer supplies scope and checks because the report does not
record every invocation option. Include both paths of a rename. Flag
other omissions in `checks`, such as a disabled optional comparison.
Do not supply a partial list as a complete one. B and C flag a missing
manifest for a confirmed declaration change or a missing lock path for a
confirmed lock change. A lock-only update needs no configuration edit.
The trial cannot prove that two inputs came from the same commit range.

## Calibration

Four [cases](cases/) reconstruct observations from the linked jobs and
PR file lists. Two synthetic controls isolate a direct update and a read failure.
The vee example isolates the npm result in v1.

| Case | C | Reason |
|---|---|---|
| [corp #15](https://github.com/gkzz/corp/actions/runs/51891903343/job/160435049433) | Confirmation | Task edits left the compared declarations unchanged. |
| [Direct update](cases/direct.json) | Summary | One npm declaration changed with no open checks. |
| [maestro-playground #91](https://github.com/gkzz/maestro-playground/actions/runs/51499694621/job/159155014748) | Summary | The lock changed while the request stayed at `latest`. |
| [dotfiles #104](https://github.com/gkzz/dotfiles/actions/runs/51798702373/job/160136631564) | Attention | An empty declaration report excludes two changed pnpm files. |
| [vee #191](https://github.com/gkzz/vee/actions/runs/51808780858/job/160168693580) | Attention | The textlint update remains visible alongside the lockfile gap. |
| [Incomplete comparison](cases/incomplete.json) | Attention | A read failure leaves the total unknown. |

A fatal failure without a report has no level. See the [12-PR replay](SAMPLE.md)
for observed frequencies. Keep these controls out of the counts.

## Consecutive trials

Before inspecting outcomes, register the UTC start and prototype revision
in [#228](https://github.com/gkzz/vee/issues/228). The proposed pilot takes
the first 12 gkzz/corp PRs opened after that start, including drafts and
non-dependency changes. Use the first completed Site workflow attempt
within seven days of each opening. Record a missing observation after
seven days. Do not substitute another PR.

- Count all 12. Distinguish skipped, no report, retrieval failure,
  invalid input, unverified range, valid incomplete and valid complete.
  Keep unavailable observations out of the rendering comparison.
- Save base, head, comparison range, vee revision, flags, JSON and complete
  changed paths privately. The [action](../../.github/actions/vee-diff/run.sh)
  removes its temporary JSON. If necessary, replay the same comparison
  offline with the same vee revision and flags. Label replays and verify
  text, diagnostics and status against the job before assigning views.
  Exclude unverifiable replays, hand-built reports, calibration and the
  corp #16 rehearsal from the primary analysis.
- Prefer independent reviewers for A, B and C on each PR. Rotate their
  assignments. With one reviewer, cycle first views A, B, C across usable
  PRs. Record repeat exposures separately. Give every reviewer the same
  access to the source evidence and the same command for view A.
- Before showing outcomes, log the first decision, reason, confirmed
  facts, open questions and next check. Time the first decision, follow-up
  checks and source replays separately. Count replays. Exclude setup
  and waiting time.
- After revealing the diff and outcome, record the specific missed edits,
  extra checks and what they uncovered. Count unsupported claims of
  verification and premature stops separately. Record zero benefit too.

Compare C with B first. Did it save time or checks for the same decision
without more misses or premature stops? Compare with A as a baseline.
Report raw counts and denominators by first view and by the first and
last six PRs. Distinguish recurring value from familiarity. Classify
Attention reasons as missing comparison coverage, broad file criteria,
input quality or reviewer questions. Record which checks added evidence.
A small pilot can justify keeping B or A. It cannot establish safety.
