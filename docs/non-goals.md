# Non-goals

The proposed MVP is limited to comparing Go dependency declarations across local Git snapshots. It does not:

- scan for vulnerabilities or assess security risk
- query external services or read release metadata
- resolve dependency graphs or identify available updates
- decide whether a change is safe or should be committed
- support other languages or package managers
- add policy engines, plugins, configuration files or output formats

See [ADR 0010](adr/0010-deterministic-dependency-diffs.md) and the [comparison specifications](specs/README.md).
