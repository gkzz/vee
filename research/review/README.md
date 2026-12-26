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
A missing scope or file list means unknown coverage. An omitted list of
checks means the reviewer supplied no extra questions.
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
A malformed report stops the trial. An incomplete report still renders.

The trial recognizes changed files by basename at any depth. It flags
`pnpm-lock.yaml`, `pnpm-workspace.yaml`, `package-lock.json`, `yarn.lock` and
`go.sum`. A changed `mise.lock` needs a corresponding lock path in the
report. These checks use file names only. They cannot establish whether
a file edit affected dependency resolution.

The reviewer supplies scope and checks because the report does not
record every invocation option. Include both paths of a rename. Flag
other omissions in `checks`, such as a disabled optional comparison.
Do not supply a partial list as a complete one.

## Calibration

The [cases](cases/) are small reconstructions from the linked jobs and
PR file lists. They illustrate the observations, not archived CI artifacts.
The vee example isolates the npm result in v1.

| Case | C | Reason |
|---|---|---|
| [corp #15](https://github.com/gkzz/corp/actions/runs/51891903343/job/160435049433) | Confirmation | Task edits left the compared declarations unchanged. |
| [maestro-playground #91](https://github.com/gkzz/maestro-playground/actions/runs/51499694621/job/159155014748) | Summary | The lock changed while the request stayed at `latest`. |
| [dotfiles #104](https://github.com/gkzz/dotfiles/actions/runs/51798702373/job/160136631564) | Attention | An empty declaration report excludes two changed pnpm files. |
| [vee #191](https://github.com/gkzz/vee/actions/runs/51808780858/job/160168693580) | Attention | The textlint update remains visible alongside the lockfile gap. |

## Consecutive trials

Choose the repository and starting PR before inspecting outcomes. Log
every PR from that point, including skips and missing reports. Keep calibration
separate. Save the base, head, vee revision, flags and input privately.
Give different reviewers the same evidence with different views when
possible. Rotate views across reviews. Record repeated exposure.

Before revealing the diff or outcome, record the view, level, elapsed
review time, findings, next check and reason to stop or continue. Exclude
setup and waiting time. Afterwards, record missed changes, unnecessary
checks, false confidence and cases with no benefit. Track level frequency
and recurring usefulness. If Attention dominates, inspect whether the
comparison missed evidence or the file criteria flagged irrelevant edits.
