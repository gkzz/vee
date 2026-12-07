# MVP non-goals

The initial release covers Go module change review. Candidate selection and updates are separate projects or later work. The same applies to general scanning, SBOM generation and a vulnerability database. Package-manager resolution and other ecosystems are also outside the initial scope.

Full API compatibility, reachability, dynamic analysis, and project builds or tests are outside the first review. Evidence covers named sources and scopes. It gives developers a basis for deciding and carries no safety guarantee.

The MVP is a CLI with terminal and JSON output. The MVP defers TUI, MCP and cloud publication. It also defers GitHub Actions, Renovate and Dependabot integrations. General plugins, a policy engine and LLM scoring are later work. The MVP applies a [fixed default policy](specs/cli.md#default-policy-and-exit-status). A report-only mode is deferred. Git tag discovery, Changelog collection, and an automated scanner preparation command are deferred. A user-owned pre-commit hook can call the CLI directly.
