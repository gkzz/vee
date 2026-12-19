# Roadmap

vee focuses on local, deterministic dependency comparisons. It supports Go requirements and, under [ADR 0011](adr/0011-package-json.md), npm declarations in `package.json`.

The package.json behavior is defined by the [approved specification](specs/package-json.md). [Issue #114](https://github.com/gkzz/vee/issues/114) tracks repeatable dogfooding against real dependency updates and review clarity before release preparation proceeds.

Discuss proposed changes first. See [non-goals](non-goals.md) for current exclusions and the [specification index](specs/README.md) for supported behavior.
