# MVP contract proposal

After updating a Go dependency and staging the manifests, run `vee review --staged`. Group changes by owning manifest and module. For a version change show both declared versions, known advisory transitions, release notes across the interval, and Go requirements. Show missing information next to the affected section and end with a checklist.

## Scope

- Parse regular tracked Go manifests from the two snapshots with x/mod. Compare requirements as Added, Removed, Upgraded, Downgraded, or Unchanged. Show independent indirect and replacement changes. Equal semver precedence with different version strings gets an explicit version-change reason without a fabricated direction.
- Report manifest-level changes and separately list Go and toolchain directives. Compare each manifest path independently. Expose workspace directives and affected scope as limitations where effective selection is unknown.
- Associate go.sum changes with the manifest scope and show checksum-only changes. Go requirements are declarations, and indirect annotations are distinct from a selected transitive graph. A local replacement, unresolved workspace override, or excluded version limits applicability.
- Build the review scope from changed declarations and directives that affect their targets, including a `go.work` replacement change with an identical `require`. Apply supported workspace and module replacement rules using the captured manifest inputs on each side. Collect evidence for exact versioned targets when the mapping is established. Show unresolved targets with their reason. Defer transitive graph and repo-wide results.
- Run OSV-Scanner in Docker for eligible vulnerability inputs using a pre-positioned official image and a shared local DB revision. An eligible side remains planned even when its counterpart is a local or unresolved replacement. An incomplete planned check or a confirmed Introduced advisory stops the review for pre-commit purposes, with incomplete taking precedence. See [CLI statuses](cli.md).
- Use version-specific upstream Go metadata, local release data, and an optional GitHub Releases provider for user-approved public upstream mappings.
- Make missing, disabled, stale, failed, and partially collected evidence visible. Review items cover introduced and persisting advisories, upstream Go requirement increases, upstream deprecation or migration signals, unresolved replacements, and incomplete evidence. Report API compatibility and runtime behavior as NotChecked.

## Acceptance and test plan

| Area | Fixture and expected outcome |
| --- | --- |
| Git and dependencies | Upgrade, downgrade, add, remove, empty diff, unborn HEAD, deletion, rename, staged/unstaged divergence, alternate index, conflict, symlink, local replace, workspace and nested modules. Assert captured inputs and unchanged working tree/index. |
| Vulnerabilities | Introduced, Resolved, Persisting and Unknown with alias overlap, dataset mismatch, unsupported versions, missing output members, partial output, invalid JSON, missing DB, failure and timeout. Preserve valid observations and specific errors. |
| Releases | Upgrade and downgrade intervals, submodule tags, pagination with a next page beyond the limit, missing notes, unmapped tag and stale cache. Preserve fetched notes, mark truncated pagination Partial, and report Git tags and Changelog as unchecked. |
| Directive-only changes | An unchanged require with a staged workspace replacement change appears in the report. Test a versioned target and a local target. Scan the eligible side in a mixed pair and mark the comparison Unknown. |
| Pre-commit status | No planned targets needs neither Docker nor DB. Missing Docker, missing DB, timeout, or missing required coverage with planned targets produces a partial report and a stop status. Introduced alone stops, Persisting alone does not, and simultaneous Introduced and incomplete checks preserve both reasons with incomplete taking precedence. |
| Go requirements | Compare project and upstream directives independently. Keep missing endpoint metadata visible. |
| Reports | Fixture demonstrates an advisory improvement and a higher Go requirement in one human-readable and JSON report. Assert deterministic order and reason codes. |
| Trust boundaries | No default network or project execution. Simulate private dependency, hostile Git config and provider input. Assert no private identifiers or credentials leave the configured boundary. |

Use temporary Git repositories, fixed advisory and release data, fake subprocesses, and an intercepted HTTP transport. Keep a pinned scanner contract test isolated and independent of live databases.
