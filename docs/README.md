# vee documentation

## Using vee

| Task | Documentation |
| --- | --- |
| Run your first comparison | [Quickstart](../README.md#quickstart) |
| Choose inputs and checks | [Dependency coverage](dependency-coverage.md) |
| Investigate a missing update | [Troubleshoot an empty report](dependency-coverage.md#troubleshoot-an-empty-report) |
| Diagnose a failed dependency review | [Troubleshooting](troubleshooting.md#vee-diff) |
| Configure a repository | [Settings examples](dependency-coverage.md#project-settings-examples), [precedence](specs/project-settings.md#precedence-and-examples) and [candidate validation](specs/project-settings.md#check-a-proposed-settings-file) |
| Review pull requests in CI | [GitHub Actions](github-actions.md) |
| Consume reports in scripts | [JSON output](specs/staged-diff.md#json-output) and [exit status](specs/staged-diff.md#output-and-exit-status) |
| Display a saved report | [`vee show`](specs/show.md) |
| Migrate existing scripts | [Breaking changes and migration](specs/staged-diff.md#breaking-changes-and-migration) |

## Development

- [Development workflow](development.md)
- [Specification-driven TDD](tdd.md)
- [Testing strategy](testing.md)
- [Release guide](release.md)
- [Contributing](../CONTRIBUTING.md), [writing guide](writing.md) and [discussion guide](discussions.md)

## Product and design

- [Product vision](product-vision.md)
- [Specifications](specs/README.md) and [package contracts](specs/internal/README.md)
- [Architecture](architecture.md), [domain model](domain-model.md) and [threat model](threat-model.md)
- [Roadmap](roadmap.md)
- [Non-goals](non-goals.md)
- [Architecture decisions](adr/README.md) and [the switch to local comparisons](adr/0010-deterministic-dependency-diffs.md)
- [GitHub Discussions](https://github.com/gkzz/vee/discussions)
