# Can a project share mise comparison options?

Research for [Spike 1](https://github.com/gkzz/vee/issues/181). This experiment has no approval for release.

## Hypothesis and acceptance criteria

A baseline file can select existing modes for both snapshots. Require the same text, JSON, diagnostics and status as explicit flags. Keep lock-only updates when a target disables comparison. Reject malformed settings before emitting a report. Replay must work without settings.

## Background and prior art

Can local and CI reviews share scope without a growing list of flags? [The trial](https://github.com/gkzz/vee/issues/114) tracks real reviews. [#142](https://github.com/gkzz/vee/discussions/142) asks what reviewers can conclude. [#163](https://github.com/gkzz/vee/discussions/163) calls for correct grouping on Renovate changes. A synthetic test can establish feasibility. It cannot measure how often people choose different options.

[Renovate PR 47732](https://github.com/renovatebot/renovate/pull/47732) groups Dashboard options by feature. [A migration example](https://github.com/gkzz/renovate-config/issues/19) shows the cost of changing flat keys. These sources describe upstream changes. They give vee no file discovery rules. We ran neither external tool.

## Current contract and proposed input

[The CLI](specs/cli.md) and [mise lock specification](specs/mise-lock.md) require explicit lock selection. [#178](https://github.com/gkzz/vee/discussions/178) supersedes the early idea in [#168](https://github.com/gkzz/vee/discussions/168) of extending the legacy flag. [PR 179](https://github.com/gkzz/vee/pull/179) implements the separate flag. [#124](https://github.com/gkzz/vee/discussions/124) defers settings.

Try this root `.veerc.json` on the research branch.

```json
{
  "managers": {
    "mise": {
      "minVersion": { "enabled": true },
      "lockfile": { "enabled": true }
    }
  }
}
```

This selects the same options as `--mise-min-version --mise-lock-expanded`. The existing paths suffice. No scope, locations, patterns, file lists or schema selection appear in the input.

**Contract difference.** A bare `diff --json` can now produce v3 in a configured project. The approved CLI selects v1 for that invocation. [Reader probes](https://github.com/gkzz/vee/discussions/172) showed that silent undercounts matter. A v1-only consumer could reject a new report after a settings merge. [#161](https://github.com/gkzz/vee/issues/161) concerns schema publication. Keep CLI releases, settings syntax, report schema and lock input format independent.

## Prototype and precedence

[runDiff](../internal/cli/diff.go) checks explicit flags first. [applySettings](../internal/cli/settings.go) validates the whole file and fills gaps in the same diff.Options. Omission, empty objects and false leave defaults off. True enables a feature. The legacy flag wins over configured expansion. Either positive feature flag overrides false. Both lock flags together still fail with usage status 2 before Git.

Unknown keys catch typos like `lockifle`. This also means older binaries reject future keys. Null, duplicate keys, wrong types and trailing input fail. Invalid baseline data or a failed read returns 1 with stderr and no report. The caller supplied valid arguments but vee could not establish scope. No flag skips validation.

## Which revision controls scope?

| Source | Use in the experiment | Trade-off |
| --- | --- | --- |
| HEAD | Staged baseline | First commit uses defaults. A staged change cannot hide an update. |
| Index | Excluded | Convenient preview, but staged settings could suppress the same change. |
| Merge base | A...B baseline | Both snapshots use one policy even when the left tip has advanced. |
| Target commit | Excluded | A PR could disable its own lock review. |
| Working tree | Excluded | Local edits would affect historical results. |
| Explicit path | Design option only | Could preview a file but would need trust and reproducibility rules. |
| None | show | Saved reports supply everything needed for replay. |

Use flags to preview new options. To test the actual parser before merging, compare a commit containing the file against a descendant in a disposable clone. A deletion takes effect once it reaches the baseline. A bad baseline also blocks a repair comparison. Consider a visible bypass or explicit disable options if reviewers need recovery or declaration-only runs. Neither exists here.

## Experiment results

Local synthetic repositories used Git 2.56.1 and Go 1.26.0. Before implementation the disable test returned empty v1. Afterward it returned the lock update in v3. [Baseline and validation tests](../internal/cli/settings_test.go) exercise settings and real Git. [Expanded fixtures](../internal/cli/mise_expanded_test.go) compare both directions, staged and committed, with and without settings. Configured runs compare text, JSON, stderr and exit status against explicit flags on the same snapshots.

| Scenario | Expected | Actual | Result | Notes |
| --- | --- | --- | --- | --- |
| Missing file or empty object | Defaults | v1 | Supported by prototype | Empty feature and false also leave locks off |
| Minimum only | Include minimum | v1 with minimum change | Supported by prototype | Lock changes excluded |
| Lock only or both enabled | Expanded | v3 including empty results | Supported by prototype | Matched explicit flags |
| Legacy override | Fixed pair | v2 | Supported by prototype | No root grouping |
| Explicit flags over false | Both features | v3 with both | Supported by prototype | No negative flags |
| Both lock flags | Usage error | Exit 2 | Supported by existing implementation | Before Git |
| Disable or delete in target | Keep lock update | One Node update | Supported by prototype | Baseline wins |
| Add in target | Ignore new settings | v1 | Supported by prototype | Flags allow preview |
| Divergent left tip and dirty tree | Stable result | Same JSON as staged | Supported by prototype | Invalid working copy ignored |
| Hidden root pair | One update | Request, lock or joint counted once | Supported by prototype | Flags reflect individual value changes |
| Root and .config/mise | Two Node updates | One per pair | Supported by existing implementation | No reverse index |
| Unchanged pair | No update | Empty v3 | Supported by existing implementation | No affected lock |
| Orphan, ambiguity or missing side | Explain gaps | Incomplete with diagnostics | Supported by existing implementation | Exit 1 |
| Unsupported format 5 | Explain gap | Incomplete v3 | Supported by prototype | No format extension |
| Partial match failure | Keep confirmed change | Node retained, no total | Supported by existing implementation | complete is false |
| Invalid settings or missing blob | Stop | Exit 1, empty stdout | Supported by prototype | Symlink and directory rejected |
| Offline replay | Same text | File and stdin matched | Supported by existing implementation | Git absent from PATH |
| Disable all configured features | Explicit override | No such flag | Requires additional implementation | Consider recovery first |
| Implicit schema switch | Predictable consumers | Bare command can switch | Requires a design decision | No version pin |
| Nested conventions | Measure missed files | Outside scope | Deferred to Spike 2 | Conditional |
| Shared ownership | Establish identity | Outside scope | Deferred to Spike 3 | Conditional |
| Local versus CI discrepancies | Measure frequency | No field data collected | Not evaluated | Track in #114 |

## Architecture and security

[Snapshot capture](../internal/staged/git.go) reads a regular baseline blob before filtering lock paths. [Revision comparison](../internal/staged/revisions.go) uses the resolved merge base. Staged revalidation checks the HEAD identity and selected inventory with the same options. No shell evaluation, presets, network permission or external manager calls enter this path. Existing Git controls prohibit lazy fetching. Staged reads share the existing budget. Revision reads still buffer Git output without a dedicated settings size limit. Recursive tree listings omit empty directories, including a hand-built empty tree at the settings path.

The existing lock planner checks either changed member and reads its counterpart. File edits alone do not determine tool counts. The [v3 decision](https://github.com/gkzz/vee/discussions/176#discussioncomment-20647767) and [offline reader](https://github.com/gkzz/vee/pull/177) still govern representation and replay. No changes to diff, compare, report, workflows, packages outside cli and staged, or dependencies.

Relative to 93fd8a8, production Go adds 122 lines and removes 11. Tests add 219 and remove 8. No new package. Code inspection shows one extra Git blob read for a regular settings file. Absence adds no Git command but scans baseline paths for a directory. We did not measure latency.

## Recommendation and follow-up

**Gather more evidence before implementation.** A shared workflow can already select both flags. Record repeated local and CI differences that change review outcomes under [the roadmap decision](https://github.com/gkzz/vee/discussions/169#discussioncomment-20645229). Keep consumer version checks separate. Reopen discussion on #124 before shipping. Decide opt-in, baseline trust, invalid-file recovery and compatibility with older binaries. Record an ADR if automatic repository input becomes a lasting architectural rule.

The manager and feature shape could extend to npm, pnpm or Terraform. Each needs evidence for its own semantics. The current decoder only handles mise. Deferring reverse lookup forces no syntax change today. Future coverage could widen the meaning of enabled, so review defaults before expanding it.

Start [Spike 2](https://github.com/gkzz/vee/issues/182) if conventional paths repeatedly escape review. Start [Spike 3](https://github.com/gkzz/vee/issues/183) only when a real shared lock defeats known pairs or forward lookup. Neither follows automatically.

## Reproduction

Run from the branch root. The tests create temporary Git histories and require local Go dependencies.

```sh
go test ./internal/cli -run 'Test(Settings|InvalidSettings|MiseExpanded)' -count=1
go test ./...
go vet ./...
```

For a manual check, build the branch binary and put it on PATH. In a scratch repository, commit the example settings and a supported mise pair. Set origin/main to that baseline. Stage a matched lock version change, then commit it between the staged and revision checks.

```sh
vee diff --staged
vee diff --staged --mise-min-version --mise-lock-expanded
# Commit the fixture change here.
vee diff origin/main...HEAD
vee diff origin/main...HEAD --json > report.json
vee diff origin/main...HEAD --mise-min-version --mise-lock-expanded --json
vee show report.json
vee show - < report.json
```
