# vee documentation

Start with a [first comparison](usage/getting-started.md#run-your-first-comparison). If CI failed, [find your symptom](usage/troubleshooting.md#find-your-symptom). If you have a report, [decide which results you can use](usage/exit-codes.md#trust-the-result).

## Using vee

| Task | Documentation |
| --- | --- |
| Install vee and run a first check | [Getting started](usage/getting-started.md) |
| Read text, JSON or summary messages | [Output formats](usage/output-formats.md) |
| Compare local edits or a pull request | [Commands and examples](usage/commands.md) |
| Find a flag or its default | [Diff options](usage/commands.md#options) |
| Interpret a message or exit code | [CLI output](usage/exit-codes.md#cli-output) and [Action statuses](usage/exit-codes.md#action-outputs) |
| Look up a diagnostic code | [Known diagnostic codes](usage/diagnostic-codes.md#known-diagnostic-codes) |
| Investigate a failure without a code | [Messages and recovery](usage/diagnostic-codes.md#known-failures-without-a-diagnostic-code) |
| Reproduce a Renovate review | [Local replay and verification](usage/troubleshooting.md#reproduce-a-comparison-locally) |
| Understand comparison terms and limits | [Key terms](usage/comparison-rules.md#key-terms) and [limits](usage/comparison-rules.md#what-vee-does-not-compare) |
| Report a bug | [What to include and redact](usage/troubleshooting.md#when-to-report-a-bug) |
| Choose inputs and checks | [Dependency coverage](usage/dependency-coverage.md) |
| Investigate a missing update | [Troubleshoot an empty report](usage/dependency-coverage.md#troubleshoot-an-empty-report) |
| Diagnose a failed dependency review | [Troubleshooting](usage/troubleshooting.md#vee-diff) |
| Configure a repository | [Settings examples](usage/dependency-coverage.md#project-settings-examples), [precedence](specs/project-settings.md#precedence-and-examples) and [candidate validation](specs/project-settings.md#check-a-proposed-settings-file) |
| Review pull requests in CI | [GitHub Actions](usage/github-actions.md) |
| Consume reports in scripts | [JSON output](specs/staged-diff.md#json-output) and [exit status](specs/staged-diff.md#output-and-exit-status) |
| Display a saved report | [`vee show`](specs/show.md) |
| Migrate existing scripts | [Breaking changes and migration](specs/staged-diff.md#breaking-changes-and-migration) |

## Development

- [Development workflow](development/README.md)
- [Specification-driven TDD](development/tdd.md)
- [Testing strategy](development/testing.md)
- [Release guide](development/release.md)
- [Contributing](../CONTRIBUTING.md), [writing guide](development/writing.md) and [discussion guide](development/discussions.md)

## Product and design

- [What vee compares](usage/comparison-rules.md#what-vee-compares)
- [Specifications](specs/README.md) and [package contracts](specs/internal/README.md)
- [Architecture](development/architecture.md), [domain model](usage/comparison-rules.md) and [threat model](development/architecture.md#threat-model)
- [Roadmap](development/roadmap.md)
- [Architecture decisions](development/adr/README.md) and [the switch to local comparisons](development/adr/0010-deterministic-dependency-diffs.md)
- [GitHub Discussions](https://github.com/gkzz/vee/discussions)
