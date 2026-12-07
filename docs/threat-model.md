# Threat model

The caller authorizes local review. Git objects, repository paths and config, scanner output, advisory data, release notes and cache entries can all carry untrusted data. Treat publication, execution and network access as separate permissions.

| Boundary | Failure and control |
| --- | --- |
| Repo → Git | Hostile config, lazy fetching, helper execution and object replacement can change inputs or trigger side effects. Use trusted Git, direct argument vectors, a restricted environment/configuration, no replacement objects and no lazy fetch. Test partial clones and alternate index behavior. Document trusted local Git assumptions before claiming isolation from hostile repositories. |
| Git → parser | Bound paths, object sizes, counts and parse limits. Match on NUL-delimited entries and refuse symlink traversal, unmerged manifest inputs and path escape. Keep temporary paths private and close resources on deadline. |
| CLI → external provider | Pin and verify a trusted binary, pass fixed arguments, set working directory and allowlisted environment, restrict mounts, bound stdout/stderr and cancel the process group. Do not load project plugin/config, build or execute project code. |
| Network → data | Scope TLS, host and allowed public identities. Keep credentials out by default. Bound pagination and response size, distinguish HTTP failures from empty data, and retain provenance. |
| Cache → review | Treat cached payloads as data, validate schema and expected scope, use digest and freshness, avoid symlink following and share immutable revisions across the two sides. |
| Review → terminal / JSON | Escape control characters, bound text and treat upstream prose as quoted data. Never interpret instructions in releases as commands or prompts. Keep JSON structurally escaped and local by default. |

An offline scanner flag is an application setting. The scanner runs on the local Docker runtime in a digest-pinned official image with networking and implicit pulls disabled and input mounts read-only. Review status distinguishes an incomplete planned check from an input outside the supported scan scope. A pre-commit hook can be skipped and its result covers only the captured inventory. See [network policy](specs/network-policy.md).
