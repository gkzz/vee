# vee documentation

## Using vee

| I want to… | Read |
| --- | --- |
| Install vee and run my first comparison | [Getting started](usage/getting-started.md) |
| Find a command or flag | [Commands](usage/commands.md) |
| Understand CLI output and exit codes | [Outputs](usage/outputs.md) |
| Look up an error or diagnostic code | [Diagnostics](usage/diagnostics.md) |
| Investigate and resolve a problem | [Troubleshooting](usage/troubleshooting.md#find-your-symptom) |
| Review pull requests in CI | [GitHub Actions](usage/github-actions.md) |
| Check supported dependencies | [Dependency coverage](usage/dependency-coverage.md) |
| Review the experimental pnpm Action | [Experimental pnpm review](experimental/pnpm.md) |
| Understand how comparisons work | [Comparison rules](usage/comparison-rules.md) |

For a failed review, [reproduce the comparison](usage/troubleshooting.md#reproduce-a-comparison-locally) before [reporting an issue](usage/troubleshooting.md#report-an-issue).

| Configuration and automation | Reference |
| --- | --- |
| Configure a repository | [Settings examples](usage/dependency-coverage.md#project-settings-examples), [precedence](specs/project-settings.md#precedence-and-examples) and [candidate validation](specs/project-settings.md#check-a-proposed-settings-file) |
| Consume reports in scripts | [JSON output](specs/staged-diff.md#json-output) and [exit status](specs/staged-diff.md#output-and-exit-status) |
| Display a saved report | [`vee show`](specs/show.md) |
| Migrate existing scripts | [Breaking changes and migration](specs/staged-diff.md#breaking-changes-and-migration) |
| Prepare for the JSON v6 cutover | [JSON v6 migration guide](usage/json-v6-migration.md) |

## Development

- [Contributor guides](development/contributing/README.md)
- [Development workflow](development/README.md)
- [Specification-driven TDD](development/tdd.md)
- [Testing strategy](development/testing.md)
- [Release guide](development/release.md)
- [Contributing](../CONTRIBUTING.md), [writing guide](development/writing.md) and [discussion guide](development/discussions.md)

## Product and design

- [Choose what to compare](usage/comparison-rules.md#choose-what-to-compare)
- [Specifications](specs/README.md) and [package contracts](specs/internal/README.md)
- [Architecture](development/architecture.md), [domain model](usage/comparison-rules.md) and [threat model](development/architecture.md#threat-model)
- [Roadmap](development/roadmap.md)
- [Architecture decisions](development/adr/README.md) and [the switch to local comparisons](development/adr/0010-deterministic-dependency-diffs.md)
- [GitHub Discussions](https://github.com/gkzz/vee/discussions)
