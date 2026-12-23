# Upstream evidence for manifest and lockfile discovery

Spike 2 asks whether vee needs to find conventional files beyond its current exact paths. This note separates upstream behavior from the current vee contract. It records source and tests, not a new prototype or performance result. [Spike 2](https://github.com/gkzz/vee/issues/182) can be deferred after its research. Shared workspace ownership remains [Spike 3](https://github.com/gkzz/vee/issues/183).

## Renovate mise manager

Renovate's mise manager defaults to repository-wide patterns for `.mise*.toml`, `mise*.toml`, `mise/config*.toml`, `.mise/config*.toml`, `.config/mise*.toml`, `.config/mise/mise*.toml`, `.config/mise/config*.toml`, and `.config/mise/conf.d/*.toml`. These patterns recognize files for extraction. `includePaths` and `ignorePaths` filter recognized package files. `managerFilePatterns` is a manager-level setting and extends its defaults. [Manager reference](https://docs.renovatebot.com/modules/manager/), [include and ignore paths](https://docs.renovatebot.com/configuration-options/#includepaths).

The pinned source names the paths in [`configFileLocations`](https://github.com/renovatebot/renovate/blob/421b5162431c7425a8e68da996c6ec33f0d14003/lib/modules/manager/mise/config-files.ts#L1-L29). The manager uses those paths for its defaults and separately declares lock maintenance for files named `mise.lock` in [`index.ts`](https://github.com/renovatebot/renovate/blob/421b5162431c7425a8e68da996c6ec33f0d14003/lib/modules/manager/mise/index.ts#L34-L50).

### What Renovate associates

`extractPackageFile(content, packageFile)` parses the passed mise file, gathers `[tools]`, task tool and include entries, calls `findLockFile(packageFile)`, and reads that path from the local filesystem. It extracts locked versions from that lock file and reports the lock path in `lockFiles` when the file exists. The package extractor and tests show that a root `mise.toml` reads `mise.lock`, a `mise.test.toml` reads `mise.test.lock`, and an application manifest can use a monorepo root lock. [`extract.ts`](https://github.com/renovatebot/renovate/blob/421b5162431c7425a8e68da996c6ec33f0d14003/lib/modules/manager/mise/extract.ts#L74-L149), [`extract.spec.ts`](https://github.com/renovatebot/renovate/blob/421b5162431c7425a8e68da996c6ec33f0d14003/lib/modules/manager/mise/extract.spec.ts#L1289-L1322) and [lock extraction cases](https://github.com/renovatebot/renovate/blob/421b5162431c7425a8e68da996c6ec33f0d14003/lib/modules/manager/mise/extract.spec.ts#L1444-L1503).

In `lockfile.ts`, `getLockFileName` derives a colocated filename from the package file's directory, maps a config whose immediate parent is `conf.d` to its parent directory, and selects `mise.lock`, `mise.<env>.lock`, `mise.local.lock`, or `mise.<env>.local.lock` from the config filename. `findLockFile` checks ancestor directories for a `monorepo_root` declaration with `[monorepo].lockfile = true`, then routes the derived lock basename to that root. It reads manager config from local paths. [`getConfigRoot`, `readMonorepoRoot`, `findLockFile`, `getConfigType`, and `getLockFileName`](https://github.com/renovatebot/renovate/blob/421b5162431c7425a8e68da996c6ec33f0d14003/lib/modules/manager/mise/lockfile.ts#L13-L155). Tests cover default, env, local, nested, direct-fragment, and monorepo cases, including special `.config/mise.toml` root placement. The default manager pattern and tested fragment mapping do not establish extraction of mise’s nested `conf.d/<name>/mise.toml` folder fragments. [`lockfile.spec.ts`](https://github.com/renovatebot/renovate/blob/421b5162431c7425a8e68da996c6ec33f0d14003/lib/modules/manager/mise/lockfile.spec.ts#L32-L49) and [monorepo cases](https://github.com/renovatebot/renovate/blob/421b5162431c7425a8e68da996c6ec33f0d14003/lib/modules/manager/mise/lockfile.spec.ts#L71-L179).

This gives vee an independent oracle for recognized filenames, extraction, and documented mise-style lock naming. Renovate's extractor works from a local `packageFile` path and local filesystem reads. It does not compare two arbitrary Git tree object IDs, and its update automation can delegate lock generation to mise. Its mapping rules can inform tests without becoming a vee runtime dependency.

Renovate's local platform supports `renovate --platform=local --dry-run=extract`, which stops after extraction. The mode is experimental, runs only in the current directory, and does no before/after analysis. It can check which package files and dependency records Renovate extracts from a disposable fixture. It cannot establish vee's two-snapshot behavior. [Local platform docs](https://docs.renovatebot.com/modules/platform/local/).

## mise configuration and lock rules

mise's active project config can come from each directory in its configured search chain, with global and system config also loaded. Its filename set includes `mise.toml`, `.mise.toml`, `mise/config.toml`, `.mise/config.toml`, `.config/mise.toml`, `.config/mise/mise.toml`, `.config/mise/config.toml`, `.tool-versions`, environment and local variants, and `conf.d` fragments. The pinned `MISE_CONFIG_FILENAMES` list and local variant list appear in [`src/config/filenames.rs`](https://github.com/jdx/mise/blob/f6537c051560dc972e7d87a494586323ceb82a57/src/config/filenames.rs#L177-L243). The documented search and environment rules are in [configuration](https://mise.jdx.dev/configuration.html) and [config environments](https://mise.jdx.dev/configuration/environments.html).

The important path cases in mise's `lockfile_path_for_config` are:

| Config path | Lock path from mise source |
| --- | --- |
| `mise.toml` or `.mise.toml` | `mise.lock` |
| `.mise/config.toml` | `.mise/mise.lock` |
| `mise/config.toml` | `mise/mise.lock` |
| `.config/mise.toml` | `.config/mise.lock` |
| `.config/mise/config.toml` or `.config/mise/mise.toml` | `.config/mise/mise.lock` |
| `mise.production.toml` | `mise.production.lock` |
| `mise.local.toml` | `mise.local.lock` |
| `mise/conf.d/*.toml` | `mise/mise.lock` |

`lockfile_path_for_config` derives the lock filename from local/environment config status and puts `conf.d` fragments in their parent's directory. It can route subproject locks to a monorepo root when given a configured root. The source is at [`src/lockfile.rs`](https://github.com/jdx/mise/blob/f6537c051560dc972e7d87a494586323ceb82a57/src/lockfile.rs#L4815-L4872). Unit tests assert root, hidden `.mise`, and both `.mise/conf.d` and `.config/mise/conf.d` examples in [`src/lockfile/tests.rs`](https://github.com/jdx/mise/blob/f6537c051560dc972e7d87a494586323ceb82a57/src/lockfile/tests.rs#L2537-L2580), with monorepo routing in [the following cases](https://github.com/jdx/mise/blob/f6537c051560dc972e7d87a494586323ceb82a57/src/lockfile/tests.rs#L2627-L2668). The `.config/mise/config.toml` and `.config/mise.toml` layouts are also listed in the official [lockfile contract](https://mise.jdx.dev/dev-tools/mise-lock.html#which-lockfile-a-tool-uses).

mise has explicit shared-lock semantics. `[monorepo] lockfile = true` can route project config roots to root lock files. The meaning of nested config roots and shared entries needs more than a filename scan. [Monorepo documentation](https://mise.jdx.dev/tasks/monorepo.html).

`mise config ls --json` lists the config files currently loaded by the mise process. Its source obtains `Config::get()` and serializes `config.config_files`; it answers what this process loaded in its current environment. [`ConfigLs::display_json`](https://github.com/jdx/mise/blob/f6537c051560dc972e7d87a494586323ceb82a57/src/cli/config/ls.rs#L127-L141), [CLI reference](https://mise.jdx.dev/cli/config/ls.html). It does not inspect a supplied Git tree or independently map every manifest to its lock. A pinned mise binary can serve as a discovery oracle in an isolated fixture directory, with a controlled home/config root and explicit environment. Record the binary version and environment. Keep machine config and `MISE_ENV` inputs out of the fixture. Materialize each snapshot separately if comparing snapshot-specific discovery. Use only read-only listing commands.

## Git snapshot primitives

vee already has Git-native inputs for discovery. Revision mode uses `git ls-tree -r -z <tree>` and reads blobs by object ID. Staged mode reads the HEAD tree, `git ls-files --stage -z`, and cached changed paths. Git documents tree inventory, index inventory, changed-path output and object reads in [`ls-tree`](https://git-scm.com/docs/git-ls-tree), [`ls-files`](https://git-scm.com/docs/git-ls-files), [`diff`](https://git-scm.com/docs/git-diff) and [`cat-file`](https://git-scm.com/docs/git-cat-file). NUL-separated records preserve unusual paths. Pathspecs can limit these commands, though pathspec syntax has Git-specific magic. [Pathspec glossary](https://git-scm.com/docs/gitglossary#def_pathspec).

**Observed in vee source and tests.** [`internal/staged/revisions.go`](../internal/staged/revisions.go) lists commit trees. [`internal/staged/git.go`](../internal/staged/git.go) reads the index, cached changed paths, and blobs. [`internal/cli/mise_test.go`](../internal/cli/mise_test.go) exercises nested `mise.toml` and `.mise.toml` recognition and excludes nested `.config/mise/config.toml`, local/environment files, and locks from declaration comparison. [`internal/diff/mise_lock.go`](../internal/diff/mise_lock.go) owns the current fixed lock pairs. These are source/test observations, not new benchmark results.

Git gives two distinct practical choices. Changed paths plus a short list of conventional sibling paths can keep unchanged counterparts while avoiding a full repository scan. A full tree or index inventory is useful when unchanged candidate manifests must be considered. Either can stay snapshot-based and offline. This note has no measured cost comparison.

## Candidate paths and consequences

| Candidate | Current vee contract | Upstream evidence and consequence |
| --- | --- | --- |
| Root `mise.toml` / `.mise.toml` and `mise.lock` | Declaration paths are recognized. Expanded lock comparison pairs both root names with root `mise.lock`. | Both mise and Renovate recognize these names. Preserve the current pairing and inspect both snapshots when either known member changes. |
| Root `.config/mise/config.toml` and `.config/mise/mise.lock` | Existing fixed pair. | Both upstreams recognize the config path. mise source derives the colocated lock. This is already covered by vee's pair. |
| `.config/mise.toml` and `.config/mise.lock` | Not recognized by vee today. | mise source and Renovate's patterns recognize this layout. Its lock path differs from `.config/mise/config.toml`. A missed real review would justify a separate pair test. |
| `.mise/config.toml` / `.mise/mise.lock` | Not recognized by vee today. | mise source and Renovate recognize it. The hidden config directory's lock is `.mise/mise.lock`. |
| `mise/config.toml` / `mise/mise.lock` | Not recognized by vee today. | Both upstreams recognize the config pattern. The lock is placed in the `mise/` directory. |
| Nested `apps/api/mise.toml` or `.mise.toml` | vee compares nested files; expanded lock support only associates root-level pairs. | Upstreams recognize nested names. Per-directory mise normally uses a colocated lock. An ancestor monorepo can redirect it. The detection is simple; deciding independent versus shared ownership is Spike 3 territory. |
| Environment `mise.production.toml` / `mise.production.lock` | Excluded by vee. | mise and Renovate derive environment-specific lock names, but loading depends on active environment. Do not treat every environment as active by default. |
| Local `mise.local.toml` / `mise.local.lock` | Excluded by vee. | Both upstreams recognize these names. mise documents local files as personal, and their lockfiles can be untracked. Inclusion needs an explicit user case. |
| Direct `conf.d/*.toml` fragments | Excluded by vee. | mise routes direct fragments to their containing config root lock. Renovate defaults include `.config/mise/conf.d/*.toml`; its resolver special-cases files whose immediate parent is `conf.d`. |
| `conf.d/<name>/mise.toml` folder fragments | Excluded by vee. | mise lists and routes folder fragments to the containing config root lock. Renovate’s default pattern does not list this form, and its resolver’s `getLockFileName` source does not show the same folder-parent rule. Treat Renovate parity for this form as unconfirmed. |
| `.tool-versions` | Excluded by vee. | mise and Renovate recognize it as input, but mise says tool entries only present there are not written to a lock. Do not invent a lock pair. |
| Monorepo root lock | vee supports root lock grouping only for its existing root config paths. | mise and Renovate parse monorepo settings and can associate multiple config roots with one lock. Shared ownership and counting need Spike 3 evidence. |

Renovate's and mise's recognized filenames answer which files their tools load. They do not alone define vee's supported comparison scope, environment selection, Git snapshot behavior, or report ownership.

## Reuse choices and limits

| Choice | What it can reuse | Limitation |
| --- | --- | --- |
| Extend vee's exact paths | Existing parser and Git snapshot code. No dependency. | vee must test each newly supported path and counterpart rule. |
| Start from Git changed paths | Existing diff output and path handling. Add only exact sibling naming rules. | Cannot infer shared ownership from names. |
| Inventory tree/index paths | Exact snapshot file set, including unchanged siblings. Existing Git dependency. | See the [local measurements](discovery-spike.md). Parse NUL records and preserve file modes. |
| Run `mise config ls --json` in fixtures | mise-authored current-environment config list and precedence. | Filesystem and environment view only. Requires a pinned mise executable for the oracle. |
| Run Renovate local extract | Independent view of manager-recognized files, parsed dependency records and lock paths. | Experimental filesystem-only extraction; no two-revision comparison. Requires a pinned Renovate/Node setup. |

Any oracle run should use disposable snapshots and pin Git, mise and Renovate versions. Control the process environment, home directories, Git settings, selected mise environment and Renovate inherited config. Do not run install/update hooks, mise lock, trust, package managers or external downloads. Do not write to the user's worktree or index, fetch Git objects, or treat upstream defaults as a reason to expose user-configurable patterns.

No upstream binary was run for this note. It records inspected source and test contracts. See [the experiment](discovery-spike.md) for measurements and the isolated mise check.
