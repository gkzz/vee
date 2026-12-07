# MVP non-goals

The initial release covers Go module change review. Candidate selection and updates, a general scanner or SBOM generator, a vulnerability database, package-manager resolution, and other ecosystems are separate projects or later work.

Full API compatibility, reachability, dynamic analysis, and project builds or tests are outside the first review. Evidence covers named sources and scopes. It gives developers a basis for deciding and carries no safety guarantee.

The MVP is a CLI with terminal and JSON output. TUI, MCP, cloud publication, GitHub Actions integration, Renovate and Dependabot integrations, general plugins, a policy engine, and LLM scoring are deferred. The MVP uses fixed exit rules for introduced advisories and incomplete planned vulnerability checks. Git tag discovery, Changelog collection, and an automated scanner preparation command are deferred. A user-owned pre-commit hook can call the CLI directly.
