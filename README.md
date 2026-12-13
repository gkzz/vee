# vee

**Know before you upgrade.**

vee (Version Evidence Explorer) is a local CLI for reviewing staged Go dependency changes before committing them.

It shows version changes, available version metadata, upstream Go requirements, GitHub release notes, and reported vulnerabilities. vee complements vulnerability scanners and dependency update tools by reviewing changes you selected, showing the evidence it collected and where information is unavailable.

## Use

Build with Go 1.26 or later. The current tests use Git 2.56.1.

```sh
go build -o /tmp/vee ./cmd/vee
/tmp/vee review --staged --allow-osv \
  --allow-osv-target golang.org/x/mod@v0.42.0 \
  --allow-osv-target golang.org/x/mod@v0.43.0
/tmp/vee sync --from /path/to/prepared-evidence.json
/tmp/vee review --staged
/tmp/vee evidence go --staged --allow-module golang.org/x/mod --out /tmp/go-requirements.json
/tmp/vee review --staged --go-evidence /tmp/go-requirements.json --format json
/tmp/vee evidence version --staged --allow-module golang.org/x/mod --out /tmp/version-metadata.json
/tmp/vee evidence retraction --staged --allow-module golang.org/x/mod --out /tmp/retractions.json
/tmp/vee review --staged --go-evidence /tmp/go-requirements.json --version-evidence /tmp/version-metadata.json --retraction-evidence /tmp/retractions.json --format json
/tmp/vee evidence release --staged --allow-module github.com/klauspost/compress --mapping /path/to/release-mappings.json --out /tmp/releases.json
/tmp/vee review --staged --release-evidence /tmp/releases.json
```

Use `--allow-osv` to permit HTTPS requests to OSV for the current review. Repeat `--allow-osv-target` with each exact public module version in the staged change. The command sends authorized Before and After targets in one batch. A required target outside the allowlist or matching `GOPRIVATE` leaves the review incomplete. See the [online review contract](docs/specs/online-osv.md#plan-and-authorize).

Read **Suggested checks** for follow-up questions about advisory applicability, Go toolchains, retractions and gaps in supporting evidence. These suggestions can appear even on an allowed review. Each [JSON checklist item](docs/specs/cli.md#review-checklist) links to the declaration and the report fields behind it.

If an online review blocks, read **Blocking reasons and next steps** at the end of the report. The [JSON recovery entries](docs/specs/cli.md#recovery-guidance) link each action to the relevant change or review reason. Missing supporting evidence alone does not block the review.

Keep evidence files outside the changes being reviewed. In the retained local workflow, sync and review default to `vee/evidence.json` in the user configuration directory and accept `--evidence FILE` to override it. Sync creates missing destination directories, validates the input and installs it atomically. For the same source, sync rejects an older observation or dataset. Sync and required review lookups require a known provider version and both timestamps within 30 days. A review with no required lookups can run without evidence. The [local evidence contract](docs/specs/offline-vuln.md) describes what a producer must supply.

Use `vee evidence go` to fetch upstream Go requirements for supported staged changes. The three Go Module Proxy acquisition commands use the same authorization. Repeat `--allow-module` for each public module you permit. Acquisition sends those module paths and versions to the public Go Module Proxy. vee excludes private modules using `GOPRIVATE` from its process environment. If you saved the setting with `go env -w`, also set the variable in the environment when running vee.

Acquisition replaces the output file with the valid observations from the current run. It exits with status 1 if any targets are skipped or fail. If every target is skipped or fails, the new file contains an empty `modules` array. See the [acquisition contract](docs/specs/go-requirements.md#acquisition-and-acceptance) for limits and trust assumptions.

Supply the generated or a prepared [Go version requirement evidence file](docs/specs/go-requirements.md) with `--go-evidence FILE`. vee compares exact module versions and checks the target's directive against the owning project's staged go directive. Check results are advisory and independent of the vulnerability decision. The build environment is outside this comparison.

Use `vee evidence version` to collect exact target-version metadata from the Go Module Proxy. Supply the resulting [version metadata evidence](docs/specs/version-metadata.md) with `--version-evidence FILE` for offline review. vee reports version movement and the target version kind even without evidence. With evidence, it shows the proxy’s version creation time, age in whole days, and source when available. The check is advisory.

Use `vee evidence retraction` to collect module version lists and the selected source version's `.mod` file. Supply the resulting [retraction evidence](docs/specs/retraction.md) with `--retraction-evidence FILE` for offline review. vee reports whether the staged target was retracted as of the list observation time. Evidence older than 24 hours is unknown, while an earlier positive observation and its rationale remain visible. Retraction is advisory and does not change policy or exit status.

Use `vee evidence release` to collect public GitHub release notes for explicitly mapped, authorized same-module upgrades. Supply a trusted mapping file and a separate `--allow-module` for each module you permit. The command uses anonymous GitHub API requests. Supply the output with `--release-evidence FILE` for offline review. Reports show matching published releases and state when a release or body is missing. See the [release notes contract](docs/specs/release-notes.md) for the version interval and coverage rules.

Review reads local Git data. Vulnerability lookups use OSV only with explicit approval. Supporting checks read the evidence files you provide. Exit `0` allows the change, `3` reports incomplete required evidence or unsupported scope, and `4` reports a newly introduced advisory. Execution failures return `1` and invalid invocation returns `2`. The retained local evidence workflow can suggest an alternative when the target has a reported advisory. It suggests the lowest newer stable release in the same module and major version with a complete, clean observation. The suggestion leaves the policy decision unchanged.

See the [pre-commit example and verification steps](docs/testing.md#pre-commit-verification) to run a staged review from a developer-controlled Git hook.

## Scope and status

The current CLI covers changed `require` versions in regular staged `go.mod` files, including additions and removals. Workspace changes and unsupported declaration contexts can block with an explicit reason. A decision applies to the reviewed declarations and observed findings. Resolved versions, transitive dependencies, vulnerable code reachability, and build results are outside this scope.

The [online review decision](docs/adr/0007-online-review-flow.md) limits the supported design to online review. The existing offline CLI and tests are retained. The [OSV decision](docs/adr/0008-osv-query-results.md) defines the provider boundary. The [roadmap](docs/roadmap.md) tracks further verification and rollout. The [MVP proposal](docs/specs/mvp.md), [architecture](docs/architecture.md), and [threat model](docs/threat-model.md) describe the broader design.

See the [contribution guide](CONTRIBUTING.md) for commit messages and pull requests. The [documentation index](docs/README.md) lists development guides and design references.

## Development setup

See the [development guide](docs/development.md#documentation-tooling) to set up and run documentation checks. Run `make help` to list the available targets.
