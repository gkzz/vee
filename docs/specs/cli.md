# CLI proposal

```sh
vee review --staged
vee review --staged --format json
vee review --staged --allow-network
```

Require `--staged` for this command. Default to text, no network, and a bounded review. Accept trusted local evidence and DB paths and release mappings via explicit invocation or user-owned settings. Derive review scope from the captured Git changes. Repository-owned settings cannot exclude dependencies or expand permissions in the MVP.

Text and JSON share one normalized report. JSON carries a schema version, deterministic ordering, actual review scope, exclusions or skips with reasons, per-side observations, coverage, provenance, and every applicable stop reason. Diagnostics go to stderr. A provider deadline yields a partial report if core inputs remain valid.

| Proposed status | Meaning |
| --- | --- |
| `0` | Usable report with neither a confirmed Introduced advisory nor an incomplete planned vulnerability check |
| `1` | Fatal capture, manifest parse, or output failure |
| `2` | Invalid arguments |
| `3` | At least one planned vulnerability check was incomplete |
| `4` | At least one confirmed Introduced advisory |
| `130` | Handled user interrupt |

Fatal failures and user interrupts have their own statuses. When both review stop reasons apply, return `3` and retain both reasons and all confirmed findings in the report. Persisting advisories, explicitly out-of-scope vulnerability inputs, and gaps in release or Go metadata evidence do not by themselves trigger a nonzero exit.

A user-owned pre-commit hook can call the command once and propagate its status. Run the existing secret scan independently. An empty vulnerability plan requires neither Docker nor a DB. The CLI has no hook installation side effects.

## Illustrative output

```text
HEAD → Git index   Network disabled
go.mod · example.org/library  v1.2.0 → v1.5.0
  Advisory EXAMPLE-1 resolved (declared module scope, local DB sha256:…)
  v1.3.0  Added service-account support
  v1.5.0  Deprecated legacy authentication API
  Release coverage partial (local bundle, v1.4.0 notes unavailable)
  Upstream Go requirement 1.22 → 1.24 (cached endpoint go.mod files)
  API compatibility and runtime behavior  NotChecked

  [ ] Verify Go 1.24 in the environments that build this project
  [ ] Check whether the project uses the deprecated authentication API
  [ ] Review the missing release notes
```
