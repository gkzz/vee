# vee

Compare Go, npm and mise dependencies across local Git snapshots.

## Quick Start

With Go 1.26 or later, install vee from the root of this repository.

```sh
go install ./cmd/vee
```

Add your Go binary directory to `PATH`. Run this command in a Git repository with staged dependency changes.

```sh
vee diff --staged
```

[Usage](docs/usage.md) · [Documentation](docs/README.md)
