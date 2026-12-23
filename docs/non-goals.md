# Non-goals

vee compares Go, npm and mise dependency declarations across local Git snapshots. The following tasks fall outside its scope.

- scan for vulnerabilities or assess security risk
- query external services or read release metadata
- resolve dependency graphs or identify available updates
- decide whether a change is safe or should be committed
- resolve npm ranges, read lockfiles beyond the [supported mise pair](specs/mise-lock.md) or run package managers
- add policy engines or plugins

See the [comparison specifications](specs/README.md) for supported declarations. The [roadmap](roadmap.md) covers planned report output. [Discussion #124](https://github.com/gkzz/vee/discussions/124) defers optional CLI settings.
