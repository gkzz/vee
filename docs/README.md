# vee documentation

| Reader question | Start here |
| --- | --- |
| How do I review an update? | [First review](../README.md#use) and [pre-commit example](testing.md#pre-commit-verification) |
| How does review work? | [Architecture](architecture.md) and [domain model](domain-model.md) |
| What behavior can I rely on? | [Product specifications](specs/README.md) and [CLI status](specs/cli.md#default-policy-and-exit-status) |
| Where is it implemented and tested? | [Package specifications](specs/internal/README.md) |
| What has been verified? | [Roadmap](roadmap.md) and [testing strategy](testing.md#verification-levels) |
| Why did we choose this design? | [Architecture decisions](#architecture-decisions) |

## Development

- [Development workflow](development.md)
- [Specification-driven TDD](tdd.md)
- [Testing strategy](testing.md)
- [Writing guide](writing.md)

## Product and design

- [Product vision](product-vision.md) and [planned milestones](roadmap.md#planned-milestones)
- [Original staged review goals](vision.md) and [MVP non-goals](non-goals.md)
- [Threat model](threat-model.md)
- [Design proposals on GitHub Discussions](https://github.com/gkzz/vee/discussions)
- [Tool research](existing-tools.md) and [renodash design history](migration.md)
- [Local comparison and update discovery inventory](research/dependency-workflow.md)

## Provider investigations

- [OSV API lookup coverage](research/osv-api-coverage.md)
- [Prepared Go advisory dataset](research/prepared-go-advisories.md)
- [Compare Go vulnerability sources](research/go-vulnerability-sources.md)
- [Grype v0.122.1 provider verification](research/grype-provider-profile.md)
- [OSV-Scanner v2.7.1 provider verification](research/osv-scanner-v2.7.1-profile.md)
- [OSV-Scanner offline evidence contract](research/osv-scanner-contract.md)
- [OSV-SCALIBR offline matching](research/osv-scalibr-matcher.md)
- [govulncheck provider profile](research/govulncheck-provider-profile.md)

## Architecture decisions

The [ADR index](adr/README.md) lists accepted decisions and links to their design history. Start with [the online review workflow](adr/0007-online-review-flow.md) and [the choice of OSV](adr/0008-osv-query-results.md).
