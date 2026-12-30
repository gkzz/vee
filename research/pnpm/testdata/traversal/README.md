# pnpm traversal baseline

[Issue #250](https://github.com/gkzz/vee/issues/250) records behavior before the [Go migration](https://github.com/gkzz/vee/discussions/248#discussioncomment-20772692). Run the [offline checks](../../../../docs/development/testing.md#pnpm-research-checks) from the vee root.

The [Go tests](../../summary/baseline_test.go) and [private trial tests](../../fixtures.mjs) compare `pnpm-lock.base.yaml` with each file below. The base has a self-cycle, a reachable sibling and an unreachable snapshot. The public summary hides counts by default. Private reports keep the path evidence that explains each result.

| Head | Public summary | Private comparison |
| --- | --- | --- |
| pnpm-lock.base.yaml | Unchanged | Compared, same cycle on both sides |
| pnpm-lock.downgrade.yaml | Compared | One sibling downgrade despite the cycle. The unused snapshot stays outside the comparison. |
| pnpm-lock.peer.yaml | Partial | Changed peer context blocks the subtree and its apparent downgrade. |
| pnpm-lock.ambiguous.yaml | Partial | Conflicting references block the sibling change. |
| pnpm-lock.removed.yaml | Partial | Compared, with one removed cycle edge and one sibling downgrade |
| pnpm-lock.unsupported.yaml | Unsupported | Unsupported lockfile version |

The removed edge illustrates an intentional difference. The public counts cover matched paths only, so an unmatched path leaves a gap. The private trial can report that removal explicitly. Preserve both interpretations when sharing traversal.

A missing root file is a Git input failure. The [Action tests](../../summary/action_test.go) remove the head file and expect a generic unavailable message while the non-blocking action exits successfully. The public command reports the same gap with exit 2. The [private tests](../../trial.test.mjs) start without a base file. Direct review fails, while history records an addition boundary. They also check that the research lockfile digest identifies the prototype dependencies independently of the reviewed snapshot.

## Replay inputs

These are the observations from [Discussion #248](https://github.com/gkzz/vee/discussions/248) with vee at `e5f008c50068ca60821f24811cf2f326eb29539f`. Use local clones of the gkzz repositories containing both commits. The [migration replay](#migration-parity) passes these IDs to the historical summary and the current binary in `--root-only` mode. The [default summary](../../../../docs/experimental/pnpm.md#github-actions) checks selected roots. The last two rows exercise changed textlint inputs. Keep private output local.

| Repository | Base | Head | Public result |
| --- | --- | --- | --- |
| vee | `bc3802379328269d2e9840890be7dcca4ed2958d` | `e5f008c50068ca60821f24811cf2f326eb29539f` | Unchanged |
| dotfiles | `f044e3a48dacce73838e2abc946fd098b759ca02` | `e4474fde105c112acd658c8c4863c824620c1c05` | Unchanged |
| maestro-playground | `44cb2f75104a4a1196bd330eb66b0f2409f5728f` | `2be4d65919b928daaa8b71d22fe963516ce2940a` | Unavailable |
| corp | `b390861ad41c7adb891b253e61586a0b351a95f6` | `e7f6736957f0cbe8d94ca2c9c03961df1a452317` | Unsupported |
| vee | `e0524670d5001eb7b5855cd6c042dbb0ef4813a0` | `fa3ee5b2ca4f9698a343290478dca981fb34759c` | Partial |
| dotfiles | `ed38bd1b074416dc75c6ad3d55b8ec192fd8b7ec` | `d68b618fd61aaca46477f21d288301984dbd1ea4` | Partial |

## Invalid importers and YAML depth

For a single importer with a scalar value, the public summary reports unsupported
input. The private comparison records a gap at the root, keeps the unvisited
snapshots and reports partial coverage. Policy evaluation still requires a map.

The private parser counts the document root as the first level, as the pinned
JavaScript parser does for nested flow sequences. The public parser keeps its
existing zero-based depth limit. The separate limit of 100 dependency edges
per path applies to both tools.

## Private diagnostics

Report invalid YAML structure separately from an unsupported lockfile version.
If the Go helper fails to run or return JSON, the comparison command fails
without writing a coverage report. In history, distinguish a missing parent,
a deleted lockfile and an unsupported snapshot. Reintroducing the file starts
a new history boundary.

## Migration parity

For [#252](https://github.com/gkzz/vee/issues/252), compare the current checkout
with the last implementation before the Go migration, `64809b37e016fbec25648930a05bc5e719778a41`.
Use the [research setup](../../README.md#run-from-the-vee-root) and place the
other three clones beside vee. The replay also needs the historical packages
in the local pnpm store. If the store lacks them, run
`make -s -C research/pnpm install-apply` in a separate checkout of the
pre-migration commit. That setup step may download packages.
From the current vee root, run the local check.

```sh
make -s -C research/pnpm parity
```

The [runner](../../parity.mjs) builds both summaries and loads the historical
JavaScript comparison from local Git. It restores the historical dependencies
offline in a temporary directory using the frozen lockfile. The current
research install no longer includes js-yaml. The runner checks each private
report against its own research lockfile digest, then compares the remaining
fields and their rendered output. It only reads Git objects
from the other repositories. It prints no private paths, counts or diagnostics.

Both Go implementations must run the same six public fixture tests from the
pre-migration commit. The runner rejects changes to any of the six fixture
files before comparing that pair. A skipped or missing test fails the check. The replay
table must list each pinned range once. The runner uses the current checkout
for vee, regardless of its directory name.

The six fixture pairs and six repository ranges above must agree on coverage.
Compare private reports and all three rendered stages for each available
repository pair. A missing root file must fail private review. A second YAML
document must produce the original single-document diagnostic. The experiment
does not interpret later documents.

### Results for #252

The first run against `c17cc2b` found a private diagnostic difference in
the corp range. Both versions rejected the input. Go reported generic invalid
YAML where JavaScript identified a second document. After restoring that
diagnostic, the local check passed for all six fixtures and all six ranges.

- Both public summaries matched the expected text and exit status with counts
  disabled. No private data appeared in the summaries or on standard error.
- Both private tools failed on the missing root file in maestro-playground.
  For the five other ranges, the complete reports and rendered stages matched,
  including paths, diagnostics and the research lockfile digest.
- Both changed textlint ranges retained partial public coverage. The unchanged
  ranges describe only the root lockfile.

The fixture for a removed path still distinguishes public coverage from
private path evidence. The diagnostic changes for invalid structures, process
failures and missing history described above are intentional. The replay
compares lockfile reviews, not every historical commit or policy configuration.
