# Can Git paths identify conventional mise pairs?

**Keep the current pairs.** [Spike 2](https://github.com/gkzz/vee/issues/182) found no need for user path settings. Changed paths can suggest sibling names. Both snapshots must still confirm which files exist. Neither a full scan nor a filename tells us who owns a shared lock.

The issue asks for a missed review or repeated manual path selection. This early experiment uses synthetic histories. It provides no evidence of recurring demand. Keep [project settings](https://github.com/gkzz/vee/discussions/185) independent. A manager switch can select the current scope. Widening it changes counts, completeness and exit status even if the JSON shape stays the same.

## Strategies

| Approach | Result | Recommendation |
| --- | --- | --- |
| Known pairs | Existing root and fixed lock-only checks work | Keep the current planner |
| Changed paths | Batch-check both snapshots for conventional siblings | Consider after a real missed update |
| Snapshot inventory | Same candidates in the tested histories | Reuse inventories when available |
| External delegation | Tools inspect a local environment and have their own selection rules | Avoid mandatory runtime dependencies |
| Upstream tools as test references | Isolated mise check showed environment and directory effects | Use pinned fixtures for future rules |

[Upstream evidence](discovery-upstream.md) covers Renovate, mise and Git. Git supplies path changes, entry modes, object IDs and blob reads. vee must decide which filenames count, how to check unchanged counterparts and when to report ambiguity. The [current snapshot reader](specs/git-snapshot.md) already lists trees and index entries. Adding a second scan or a general reverse index has no demonstrated benefit.

## Workloads and measurements

The [test-only prototype](../internal/cli/discovery_spike_test.go) uses two local commits. Each has 16 paths before adding generated pairs. Target edits append comments to isolate path changes from semantic updates. Dirty and untracked files stay outside the snapshots. All measurements used Linux x64, Go 1.26.0 and Git 2.56.1.

| Workload | Changes |
| --- | --- |
| Manifest | packages/api/mise.toml |
| Lock | .config/mise/mise.lock |
| Multiple | Root and fixed locks, API and web locks, production lock and an orphan |
| Sparse | First manifest and last lock among 1,500 extra nested pairs |

### Discovery only

The original measurements below ran each strategy 15 times in a row per workload. The updated probe rotates the starting strategy over 15 rounds so each strategy runs in each position five times. The table shows the median elapsed sample and its counters. Files count present candidate entries for targeted lookups and all listed entries for full inventory across both snapshots. Bytes are Go TotalAlloc deltas for that sample, excluding Git process memory. Missing candidate queries still take time. The known-pairs model skips out-of-scope nested pairs. Its short times there reflect less coverage.

| Workload | Model | Median ms | Git calls | Files | Blobs | Allocated bytes |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Manifest | known-pairs | 1.75 | 1 | 0 | 0 | 65,240 |
| Manifest | changed-paths | 9.53 | 5 | 4 | 4 | 325,752 |
| Manifest | full-inventory | 10.93 | 5 | 32 | 4 | 325,312 |
| Lock | known-pairs | 9.17 | 5 | 4 | 4 | 327,112 |
| Lock | changed-paths | 9.14 | 5 | 4 | 4 | 327,032 |
| Lock | full-inventory | 11.37 | 5 | 32 | 4 | 327,136 |
| Multiple | known-pairs | 9.89 | 5 | 10 | 10 | 331,016 |
| Multiple | changed-paths | 15.09 | 5 | 24 | 24 | 355,072 |
| Multiple | full-inventory | 11.11 | 5 | 32 | 24 | 338,240 |
| Sparse | known-pairs | 2.22 | 1 | 0 | 0 | 65,216 |
| Sparse | changed-paths | 11.52 | 5 | 8 | 8 | 331,680 |
| Sparse | full-inventory | 11.11 | 5 | 6032 | 8 | 1,343,864 |

Both broader models identified the API and web pairs, production pair, fixed pair, ambiguous root and orphan in the mixed workload. With sparse changes, targeted lookup inspected eight present entries against 6,032 listed entries. Both read eight blobs. We saw lower Go allocations for targeted lookup but no consistent speed advantage.

### Current production comparison

The [control](../internal/cli/discovery_control_test.go) calls the CLI on the same workload definitions with expanded scope and JSON. Each median covers 15 uninstrumented calls. One extra run uses a Git wrapper to count calls, NUL-delimited tree records and blob requests. Index bytes and Git status stayed unchanged.

| Workload | Median ms | Git calls | Tree records | Blobs |
| --- | ---: | ---: | ---: | ---: |
| Manifest | 19.50 | 12 | 32 | 2 |
| Lock | 23.85 | 14 | 32 | 4 |
| Multiple | 23.81 | 14 | 32 | 4 |
| Sparse | 27.66 | 12 | 6,032 | 2 |

This control includes revision resolution, parsing, diagnostics and report generation. The models only discover paths and read candidate contents. Their timing difference cannot estimate a production speedup. Cache state, process startup and small generated blobs limit generalization.

## Independent path and replay checks

[TestDiscoveryLayouts](../internal/cli/discovery_paths_test.go) separates the visible and hidden root layouts. Both strategies found a lock-only update candidate in each layout and two candidates for the independent root and fixed pairs. A changed manifest beside an unchanged second root candidate exposed a bug in the first probe. Checking only the changed manifest could hide ambiguity. Check both known names whenever either side changes. An untracked hidden file did not become a candidate.

Both strategies share candidate generation, so matching results alone can hide omissions. Independent fixtures check that a lock-only edit in `.config/mise/` finds `mise.toml` when `config.toml` is absent. When both exist, editing either manifest or the lock produces an ambiguity in the probe. Production still uses only `config.toml` for this pair.

In a separate synthetic layout, the narrow rule paired `.config/mise.toml` with `.config/mise.lock`. It classified `.mise/mise.lock` and `mise/mise.lock` as orphans next to the respective `config.toml` files. These are limitations of the probe. They do not establish that those configurations are invalid.

The same test file exercises the current v3 reader. A valid root pair replayed. Replacing both paths with `packages/api/` paths produced exit 1 and `invalid mise pair paths`. [MisePair.validPaths](../internal/report/mise_pairs.go) accepts only the two existing lock locations. An array can hold many pairs, but the current contract rejects these extra paths. Widening `lockfile.enabled` would change coverage and require a reader compatibility decision before any writer change.

## Local mise reference check

On Linux x64, mise 2026.12.1 listed six root paths in this order. The input contained the same Node declaration in every file.

1. `.mise.toml`
2. `mise.toml`
3. `mise/config.toml`
4. `.mise/config.toml`
5. `.config/mise.toml`
6. `.config/mise/config.toml`

With `MISE_ENV=production`, `mise.production.toml` came first, followed by those six. From packages/api without that variable, the API file came first. No run listed the web sibling. This checks file selection only. It cannot establish lock ownership or Git history. The experiment used a temporary home, no inherited user settings, offline mode and no installs. We did not execute Renovate.

To repeat in a disposable directory with the same mise version, run these commands in Bash.

```bash
bin=$(command -v mise)
root=$(mktemp -d)
mkdir "$root/home" "$root/project"
cd "$root/project" || exit 1
for file in mise.toml .mise.toml .config/mise/config.toml .config/mise.toml \
  .mise/config.toml mise/config.toml mise.production.toml packages/{api,web}/mise.toml
do
  mkdir -p "$(dirname "$file")"
  printf '%s\n' '[tools]' 'node = "22"' > "$file"
done
isolated=(env -i PATH=/usr/bin:/bin HOME="$root/home" MISE_OFFLINE=1 MISE_CEILING_PATHS="$root")
"${isolated[@]}" "$bin" config ls --json
"${isolated[@]}" MISE_ENV=production "$bin" config ls --json
(cd packages/api && "${isolated[@]}" "$bin" config ls --json)
```

## Limits and follow-up

These probes only handle controlled filenames and stable layouts. They combine candidate presence across snapshots. They cannot infer continuity across moves, distinguish arbitrary file modes or safely process arbitrary names through the line-based batch protocol. Keep production checks for modes, object access, missing sides and diagnostics. The [existing lock contract](specs/mise-lock.md) remains unchanged.

Revisit discovery when a review misses a conventional pair. Require evidence of actual shared ownership and a review benefit before [Spike 3](https://github.com/gkzz/vee/issues/183). A rejected nested path alone does not establish a need for workspace semantics.

## Reproduce the Git experiment

Use a Unix environment with local Go dependencies, Git and standard shell tools.

```sh
export GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off
VEE_DISCOVERY_CONTROL=1 VEE_DISCOVERY_SPIKE=1 go test ./internal/cli -run '^TestDiscovery' -count=1 -v
```
