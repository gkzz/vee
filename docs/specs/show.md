# Display a saved JSON report

**Approved** · [Discussion #135](https://github.com/gkzz/vee/discussions/135#discussioncomment-20561830)

## Read a saved report

Save a comparison as JSON. Later, display it offline from a file or standard input without a checkout. Both forms use only the saved report, as required by [ADR 0014](../development/adr/0014-report-consumers.md).

```sh
vee diff origin/main...HEAD --json > report.json
vee show report.json
vee show - < report.json
```

In CI, capture the [original exit status](staged-diff.md#output-and-exit-status) of `vee diff` before replay. A failed comparison may leave the file empty. Replay cannot recover the original status.

## Input

- Require one path or an explicit `-` for standard input. Missing arguments must never cause a read. Follow the [CLI conventions](cli.md) for help and usage errors.
- Enforce a 32 MiB limit (33,554,432 bytes) while reading either source, including whitespace. Accept a valid report at the limit. Reject one byte more and include the limit in the error.
- The initial limit covers the [17.10 MiB test report](https://github.com/gkzz/vee/discussions/135). Larger valid reports can exceed it. Revisit it using real CI reports.

## Validation

The following validation, directory and v5 rules describe current v1–v5 replay. [JSON v6 replay](#json-v6-replay) replaces them at the migration boundary.

Check the entire [JSON v1 report](staged-diff.md#json-v1), [grouped JSON v2 report](mise-lock.md#saved-reports-and-acceptance-checks), [JSON v3 report](mise-lock.md#json-v3), [JSON v4 report](mise-lock.md#explicit-directories) or [JSON v5 report](#json-v5-replay) before writing to stdout.

- Require one UTF-8 JSON object with `schemaVersion` 1, 2, 3, 4 or 5. Allow trailing whitespace. Reject duplicate keys at any depth, missing required fields, wrong types and extra data.
- Reject unpaired UTF-16 surrogate escapes before decoding. Preserve valid pairs and literal backslashes.
- Check managers, declaration types, change labels and required nulls. Accept [mise minimum requirements](mise.md#minimum-required-mise-version) alongside existing v1 reports. Keep empty version strings. Require `complete` to be true exactly when the diagnostics array is empty.
- Ignore unknown fields and accept new diagnostic codes. In v3 and v4, reject the legacy `miseLock` field alongside `misePairs`. Preserve order and recorded classifications. Never interpret diagnostic messages or repeat the comparison.
- Escape control characters in displayed data. Never open paths inside the report, access Git or the network, or write to `GITHUB_STEP_SUMMARY`.

## Explicit directory replay

[Discussion #275](https://github.com/gkzz/vee/discussions/275#discussioncomment-20795648) approved a new report version for [selected mise directories](mise-lock.md#explicit-directories). For v4, check the recorded scope before output. Reject missing, duplicate, unordered or unsafe directories and pairs outside the recorded scope. Reject a missing directory if a pair, change or diagnostic proves that a file existed beneath it. Unknown codes and unverified absence do not prove existence. Replay selected directories even when no pair changed. Preserve diagnostics and confirmed changes without consulting Git or project settings. Keep the validation rules for versions 1 through 3 unchanged.

## JSON v5 replay

Accept version 5 for [task comparison](mise-task-tools.md). Keep versions 1 through 4 unchanged. Apply the same input limits, JSON integrity checks and output rules. Check the entire [v5 payload](mise-task-tools.md#json-v5), including scope, task identities and [diagnostics](mise-task-tools.md#diagnostic-consistency), before rendering.

Show enabled checks even for empty results. Preserve task identities, grouped updates and confirmed changes. On incomplete input, replay diagnostics in order and omit the total. For invalid reports, identify the failed check on stderr and leave stdout empty. Both cases exit 1. Match direct output from file and stdin without Git or network access.

## JSON v6 replay

[Discussion #346](https://github.com/gkzz/vee/discussions/346#discussioncomment-20893049) approved [v6 as the sole format after migration](report-scope-v6.md). [Issue #317](https://github.com/gkzz/vee/issues/317) tracks the remaining field definitions, implementation and verification. The detailed record shapes below are under review.

### One format for all checks

After migration, vee reads and writes only JSON v6. Users choose snapshots and checks. vee chooses the format. Keep the same commands as checks grow, following [ADR 0022](../development/adr/0022-simplicity.md). Offer no version selector on the CLI or in [project settings](project-settings.md#configuration-responsibilities). Version the settings schema independently.

Fixed switches and separate arrays per manager make individual checks easy to find but change the report structure for each new manager. A list of enabled checks alone leaves omissions ambiguous. Use explicit check records and identify each check by the pair of string values `manager` and `kind`. This keeps the envelope stable while requiring readers to understand each check.

### Required fields

This illustrative report has all optional checks off. The same selection produces the same scope for staged and revision comparisons, whether flags or settings selected the checks.

```json
{
  "schemaVersion": 6,
  "complete": true,
  "scope": {
    "checks": [
      {"manager": "gomod", "kind": "requirements", "enabled": true},
      {"manager": "npm", "kind": "dependencies", "enabled": true},
      {"manager": "mise", "kind": "tools", "enabled": true},
      {"manager": "mise", "kind": "minimum", "enabled": false},
      {"manager": "mise", "kind": "task-tools", "enabled": false},
      {"manager": "mise", "kind": "lockfile", "enabled": false},
      {"manager": "github-actions", "kind": "step", "enabled": false},
      {"manager": "dockerfile", "kind": "base-image", "enabled": false}
    ]
  },
  "changes": [],
  "groups": [],
  "diagnostics": []
}
```

Require the fields and types shown in this example, including integer `6`, the scope object and all arrays. Apply the [input limit](#input), single-object, UTF-8, surrogate and duplicate key checks from [validation](#validation). Require exact field names. Reject unknown fields in the envelope, scope and typed records. Reject null unless explicitly allowed. Never accept legacy top-level lock fields in v6.

Require each of the eight initial checks exactly once, independent of order. The first three pairs shown always have `enabled: true`. Use the recorded boolean for every other pair. Reject missing initial checks and duplicate pairs.

For checks added later, omit disabled checks and require `enabled: true` on every recorded extension. Absence cannot establish whether the writer supported that check. Always include enabled checks, even with no changes or incomplete results. Reject unknown managers and kinds anywhere before output, even when disabled or mixed with recognized results.

An enabled `mise.lockfile` check requires an `options` object. Omit it for other initial checks. Require `mode` and `directories`. Use `"fixed"` with an empty array or `"expanded"` with an empty array or [selected directories](mise-lock.md#explicit-directories). Preserve selected directories even with no updates. Reject duplicate, unordered or unsafe directories. Disabled means lock checks are off.

### Custom manager replay

[Discussion #411](https://github.com/gkzz/vee/discussions/411#discussioncomment-20983788) approves this candidate extension. Use the baseline managers for both snapshots. Record one enabled check per type. Only `custom.regex` is supported. Require a nonempty, sorted `options.names` array of nonempty names unique across types.

Include `customChanges` exactly when that check is present. Use `[]` for no findings. Sort by `packageFile` then `name`. Require a safe path and a listed manager. Count each distinct changed pair once, separately from built-in results. Reject duplicates and equal distributions. Require `before` and `after` objects mapping nonempty versions to positive integer occurrences, at most 10,000 per side. Use `{}` for an empty side.

Require one `customManagerIncomplete` diagnostic per affected pair with a fixed message and structured name and reason. Only possible match loss requires a corresponding result with fewer observations after the change. When a nonempty after distribution has fewer observations than before, require that warning for the same manager and path. An empty after distribution can represent a deleted file, so accept it without a warning. All other failures exclude that pair. Keep independent results. Never include patterns, source lines or captured values in diagnostics.

### Change records

Each entry in `changes` requires `manager`, `kind`, `packageFile`, `depName`, `changeType`, `versionChange`, `before` and `after`. Require an enabled check and a valid repository-relative input path for that check. Use string names and exact recorded values. Each present side requires a string `value`.

Use the [declaration classifications](staged-diff.md#json-v1) below. Require both `changeType` and `versionChange`. Reject other values, omitted keys and inconsistent combinations. Preserve recorded classifications without rerunning the comparison.

| `changeType` | `before` | `after` | `versionChange` |
| --- | --- | --- | --- |
| `"added"` | `null` | Object | `null` |
| `"removed"` | Object | `null` | `null` |
| `"modified"` | Object | Different object | `"upgrade"`, `"downgrade"`, `"equalPrecedence"`, `"unchanged"` or `"unknown"` |

Use `"unchanged"` for a declaration type change with the same value. For workflow and image modifications, require `versionChange: "unknown"` even for version-like tags.

In the following table, the middle column defines `changes[].details`. The last column defines each present `before.details` and `after.details`. Require only the listed keys at each level. Omit the object where no keys apply. Reject misplaced or extra keys. Require string values for task names, job IDs and named stages.

| Check | Row identity and details | Present side |
| --- | --- | --- |
| `gomod.requirements` | Module path in `depName` | Version and `details.depType` of `require` or `indirect` |
| `npm.dependencies` | Package name in `depName` | Request and `details.depType` of `dependencies` or `devDependencies` |
| `mise.tools`, `mise.minimum` | Tool name or `mise` for [min_version](mise.md#minimum-required-mise-version) | Request string, no details |
| `mise.task-tools` | Tool name and `details.task` with the exact [task key](mise-task-tools.md#identity-checks) | Request string, no details |
| `github-actions.step` | Action path including any subpath in `depName` and job ID in `details.jobId` | Literal ref without the separating `@`, no details |
| `dockerfile.base-image` | Repository from the after side if present, otherwise the before side. Use `details.stage` for the alias or null for an unnamed stage. | Literal image reference and the image fields below |

Reject duplicate declarations within a file and check. Identify Go requirements by module path, even when the declaration type changes. For npm, distinguish sections and reserve both sections for a move. For task tools, include the task key in the identity.

Preserve repeated [workflow steps](workflow-actions.md#matching) and exact refs. Reject duplicate changes for the same named stage in one Dockerfile. Allow repeated unnamed stages and the same alias in different files. A job move or [stage rename](dockerfile.md#matching) produces a removal and an addition.

Reject bare `scratch` on either side. Allow an external repository such as `example.com/team/scratch:1`. Parse the literal reference independently and require its components to match the recorded fields.

For each image side require `details.repository`. Include `registry`, `port`, `tag` and `digest` in that object only when explicit. Use nonempty strings, a decimal port with a registry and a digest including its algorithm. Require the components to reconstruct `value` exactly. Never infer `latest`. An unnamed modification keeps the registry, port and repository. Count a combined tag and digest edit once.

### Grouped results

Keep group state separate from changes. A lock pair can have incomplete coverage and zero updates. Each `groups` entry requires `manager`, `kind`, `packageFile`, `status`, `details` and `updates`. Only enabled `mise.lockfile` accepts groups. Reject ordinary change rows for that check.

Use an empty updates array for a group with no confirmed changes. Use the lock path as `packageFile` and a string array `details.configPaths` for the configurations. Preserve the statuses `available`, `unavailable` and `incomplete`.

- Fixed mode requires one [fixed pair](mise-lock.md#saved-reports-and-acceptance-checks). Map its path to `packageFile`, use the single configuration `.config/mise/config.toml` and keep the v2 update fields and request classification.
- Expanded mode uses [v3 pair rules](mise-lock.md#json-v3) and v3 update objects with `name`, `requested` and `locked`. Map `lockPath` to `packageFile`. Apply v4 checks when directories are selected. An empty group array is valid when no pair is affected.

Check path combinations, selection, status, update ordering and uniqueness under the corresponding lock rules. Reject duplicate groups, contradictory change flags and ordinary rows duplicating grouped tools. Count a request and lock update together once per configuration and tool. Count the same tool in separate pairs separately. Group headers never contribute to totals.

### Diagnostics and rejection

Require `complete` to be true exactly when `diagnostics` is empty. Each diagnostic requires five nonempty strings as in this illustrative entry for an enabled check.

```json
{
  "manager": "dockerfile",
  "kind": "base-image",
  "packageFile": "services/api/Dockerfile",
  "code": "dockerfileImageUnsupported",
  "details": {"stage": "builder"},
  "message": "Cannot compare a variable base image."
}
```

### Diagnostic exclusions

Use one diagnostic per problem and the owning check below. Require an applicable path in `packageFile`. Never duplicate a shared failure across every enabled check. Require an enabled owner. Use the [existing codes](../usage/diagnostics.md#diagnostic-codes) for existing failures. Combine exclusions from both snapshots. Reject the entire report if a row or grouped update falls inside a known exclusion. Keep independent confirmed changes, even at the same path.

| Code | Owner and excluded results |
| --- | --- |
| `nonRegularManifest`, `manifestAbsenceUnverified` | Use `gomod.requirements`, `npm.dependencies` or `mise.tools` for the corresponding manifest. For workflows, images or locks use their respective check. Exclude every declaration and grouped update relying on that file, including tasks. |
| `ambiguousManifestMove`, `moduleIdentityChanged` | `gomod.requirements`. Exclude all requirements at the affected path. |
| `unsupportedMiseDeclaration` | `mise.tools`. Exclude tools, `mise.minimum` rows and grouped updates relying on that configuration. Mark its affected lock group incomplete. Keep independent task rows. |
| `unsupportedMiseMinVersion` | `mise.minimum`. Exclude only the `mise.minimum` row at that path. |
| `miseTaskToolsUnsupported` | `mise.task-tools`. Require `diagnostics[].details.task` and include `details.depName` for a single unsupported request. Exclude that tool in that task, or the whole task for an unsupported container. |
| `miseLockDirectoryMissing` | `mise.lockfile`. Require a selected directory. Reject rows or pairs proving its presence under the [directory rules](mise-lock.md#explicit-directories). |
| `miseLockIncomplete` | `mise.lockfile`. Require a matching incomplete group. Preserve confirmed tools in that group. |
| `workflowUnreadable` | `github-actions.step`. Exclude all steps in the unreadable workflow. |
| `dockerfileImageUnsupported` | `dockerfile.base-image`. For an unresolved image or unsupported syntax, record `diagnostics[].details.stage` if the stage alias is known. Reject any image change with that alias in the same file, including a removal. Keep independent stages. |
| `workflowReferenceUnsupported` | `github-actions.step`. For an expression, record `diagnostics[].details.jobId` if known. Exclude the unsupported occurrence. A job ID and even a repeated action path cannot identify a single step. Keep confirmed literal changes in that job. |

Require nonempty string aliases and job IDs in diagnostics. Omit `details` for unnamed or unidentified stages and unknown jobs. Without a stage identity, the reader cannot prove a conflict with a specific image row. Never infer an identity from the message.

Use string task and tool identifiers for `miseTaskToolsUnsupported`. Allow only the diagnostic keys specified for each code. Omit `details` for all other built-in codes.

Apply [lock diagnostic consistency](mise-task-tools.md#diagnostic-consistency) with v6 identities. Each incomplete group requires a lock diagnostic on its lock or configuration path. A declaration diagnostic alone cannot explain the group. Keep the separate lock failure distinct from the declaration failure.

Reject a known code with the wrong check or path. Accept unknown reason codes for known enabled checks at valid paths. Infer no exclusions from free text. Keep scripts and build argument values out of reports.

Check the entire report before rendering. Reject unknown checks in any array, including a final diagnostic after valid changes. Leave stdout empty and identify the failing field or check on stderr. For example, a reader without pnpm support must reject even an empty report declaring `pnpm.lockfile`.

```text
Cannot read report: unsupported check "pnpm.lockfile".
Upgrade vee to read this report.
```

### Reader compatibility and evolution

Decode check options and details into validated types before passing them to a shared comparison model. Reuse rendering rules across direct output, offline replay and GitHub summaries. Preserve recorded order and escape control characters. Show enabled checks even with zero changes. Derive totals from ordinary changes and grouped updates.

Build the reader first. Keep public behavior unchanged until the [migration checks](report-scope-v6.md#migration-checks) pass. Switch public readers and writers in the same release. After that switch, reject every `schemaVersion` other than 6 before rendering. Exit 1 with empty stdout and an explicit unsupported version error on stderr. Provide no conversion command.

| Extension | Compatibility decision |
| --- | --- |
| New manager or kind | Keep v6 if older readers faithfully replay or reject before output. New readers must accept earlier v6 reports without that extension. Writers omit disabled extensions. Readers cannot infer writer support from omission. |
| Optional context | Only ignore data proven irrelevant to interpretation. [#316](https://github.com/gkzz/vee/issues/316) tracks metadata. This proposal reserves no unvalidated fields. |
| Rename or remove required fields, change types, redefine completeness or change counting semantics | Introduce a new schema version. Always bump the version if a reader could silently misinterpret results. |

For example, a future pnpm lock check could identify an importer and peer context in typed details. Its contract must distinguish direct and transitive updates and define how to count them. Never count a summary count as a single dependency change by default. This example grants no pnpm support.

Test the oldest supported reader with empty, new-only, mixed and mixed incomplete reports. Include an unknown disabled check and a mixed report whose last row is unsupported.

### Replay acceptance cases

Apply the [output and exit rules](#output-and-acceptance-checks) to both file and stdin without Git or project settings. Exercise staged and revision reports with workflow and image checks alone, together and both off. Include each mise mode and combinations of checks.

| Report | Expected result |
| --- | --- |
| All optional checks disabled | Show no optional check as enabled. Keep the default dependency checks. |
| One optional check enabled with no changes | Identify that check even when the result is empty. Do not infer that a matching file existed. |
| Only grouped lock updates | Include the updates in the total. Do not report an empty comparison. |
| One matched stage with both tag and digest edits | Preserve both edits and count one change. |
| Unresolved `builder` image and a confirmed `runner` edit | Keep the `runner` edit. Reject a report that also claims a `builder` removal in the same file. |
| Expression and an independent literal ref edit in one job | Keep the literal change and the diagnostic. Reject step rows for a workflow marked unreadable. |
| Mixed incomplete results | Show confirmed changes and the incomplete label. Send diagnostics to stderr in order, omit the total and exit 1. |
| Each of v1–v5 and an unknown version after migration | Reject from file and stdin with exit 1, empty stdout and an unsupported version error on stderr. |
| Unsupported top-level mise declaration with a task update | Keep the independent task update. Reject the report if it also claims a tool update from that configuration. |
| Future check absent or explicitly unknown | Accept omission. Reject an unknown entry even with zero changes or a valid earlier row. |
| Invalid scope or contradictory results | Leave stdout empty, report the error on stderr and exit 1. |

Compare effective checks and results across direct text, offline replay, Actions logs and job summaries. Allow formatting differences. Record stdout, stderr and exit status for each reader, including older readers that reject v6 before output.

## Output and acceptance checks

Compare both input methods with the original text output for every supported manager and declaration type. Include empty results. Test outside a repository with Git unavailable.

| Case | stdout | stderr | Exit |
| --- | --- | --- | ---: |
| Complete | Default diff text | Empty | 0 |
| Incomplete | Incomplete label and confirmed changes | Diagnostics in report order | 1 |
| Read or validation failure, including malformed input near EOF | Empty | Error | 1 |
| Invalid arguments | Empty | Error and usage once | 2 |
| Help | Help once | Empty | 0 |

A write error returned to `vee show` results in exit code 1 and can leave partial output. On Unix, if stdout or stderr is a closed pipe, `SIGPIPE` can end the process before it returns an exit code.

CI must preserve the original comparison status. Check `complete` in a valid report to identify incomplete comparisons.
