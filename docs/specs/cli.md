# CLI proposal

```sh
vee review --staged
vee review --staged --format json
vee review --staged --allow-network
```

Require `--staged` for this command. Default to text, no network, and a bounded review. Accept trusted local evidence and DB paths and release mappings via explicit invocation or user-owned settings. Derive review scope from the captured Git changes. Repository-owned settings cannot exclude dependencies or expand permissions in the MVP.

Text and JSON share one normalized report. JSON carries a schema version, deterministic ordering, actual review scope, required checks, planned and completed work, exclusions or skips with reasons, per-side observations, coverage, provenance, and a separate policy result with every applicable stop reason. Diagnostics go to stderr. A provider deadline yields a partial report if core inputs remain valid.

## Default policy and exit status

After comparison, evaluate the fixed policy over the [required checks](evidence.md#required-checks-and-provider-planning) and advisory transitions. The report includes the allow or block decision and its reasons with references to the underlying evidence. Map that result to the CLI status after rendering.

| Proposed status | Meaning |
| --- | --- |
| `0` | Policy allowed the review within its stated scope |
| `1` | Fatal capture, manifest parse, scope determination, or output failure |
| `2` | Invalid arguments |
| `3` | A required vulnerability observation or comparison is incomplete, failed, or Unknown |
| `4` | At least one confirmed Introduced advisory |
| `130` | Handled user interrupt |

Fatal failures and user interrupts have their own statuses. When both policy stop reasons apply, return `3` and retain both reasons and all confirmed findings in the report. A failure to capture or parse core inputs, or to determine a bounded review scope, returns `1`. Emit trustworthy partial results when possible. An unresolved target within an identified scope returns `3`.

With complete required checks, Resolved and Persisting advisories allow the commit and remain visible. Supporting evidence failures, missing release notes, a higher minimum Go version, unchecked API compatibility, and documented scope limits are reported and do not block on their own. Exit `0` provides no safety guarantee.

A user-owned pre-commit hook can call the command once and propagate its status. Run the existing secret scan independently. An empty execution plan requires neither Docker nor a DB. An empty plan can still block if requirements are unresolved or unsupported. A trustworthy review with no relevant vulnerability changes passes without starting Docker. The CLI has no hook installation side effects.

## Illustrative output

```text
HEAD → Git index   Network disabled
go.mod · example.org/library  v1.2.0 → v1.5.0
  Advisory EXAMPLE-1 resolved (declared module scope)
  Vulnerability coverage  Complete
  Database revision      sha256:…
  Database acquired      2026-06-10 (180 days before review)
  Data updated           Unknown
  Advisories published after this dataset may be missing.
  v1.3.0  Added service-account support
  v1.5.0  Deprecated legacy authentication API
  Release coverage partial (local bundle, v1.4.0 notes unavailable)
  Upstream Go requirement 1.22 → 1.24 (cached endpoint go.mod files)
  API compatibility and runtime behavior  NotChecked

  [ ] Verify Go 1.24 in the environments that build this project
  [ ] Check whether the project uses the deprecated authentication API
  [ ] Review the missing release notes
```
