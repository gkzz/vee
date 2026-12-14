# vee documentation

## Development

- [Development workflow](development.md)
- [Specification-driven TDD](tdd.md)
- [Testing strategy](testing.md)
- [Writing guide](writing.md)

## Product and design

- [Specification index](specs/README.md)
- [Product vision](vision.md) and [MVP non-goals](non-goals.md)
- [Architecture](architecture.md), [domain model](domain-model.md), and [threat model](threat-model.md)
- [Implementation plan](roadmap.md)
- [Configurable upgrade review policy (proposal)](research/upgrade-review-policy.md)
- [Tool research](existing-tools.md) and [renodash design history](migration.md)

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

- [0001 Review staged dependency changes](adr/0001-product-direction.md)
- [0002 Reuse targeted tool capabilities](adr/0002-existing-tool-integration.md)
- [0003 Store observations independently of coverage](adr/0003-evidence-model.md)
- [0004 Default to local inputs](adr/0004-network-policy.md)
- [0005 Delegate vulnerability detection](adr/0005-delegate-vulnerability-detection.md)
- [0007 Define the online review flow](adr/0007-online-review-flow.md)
- [0008 Trust OSV query results for online reviews](adr/0008-osv-query-results.md)
