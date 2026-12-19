# Non-goals

vee compares Go and npm dependency declarations across local Git snapshots. It does not:

- scan for vulnerabilities or assess security risk
- query external services or read release metadata
- resolve dependency graphs or identify available updates
- decide whether a change is safe or should be committed
- resolve npm ranges, read lockfiles or run package managers
- add policy engines, plugins, configuration files or output formats

See [ADR 0011](adr/0011-package-json.md) and the [comparison specifications](specs/README.md).
