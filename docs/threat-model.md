# Threat model

The caller authorizes local review. Git objects and repository paths and config can carry untrusted data. Treat scanner output, advisory data, release notes and cache entries as untrusted too. Treat publication, execution and network access as separate permissions.

| Boundary | Failure and control |
| --- | --- |
| Repo → Git | Hostile config, lazy fetching, helper execution and object replacement can change inputs or trigger side effects. Use trusted Git, direct argument vectors, a restricted environment/configuration, no replacement objects and no lazy fetch. Test partial clones and alternate index behavior. Document trusted local Git assumptions before claiming isolation from hostile repositories. |
| Git → parser | Bound paths, object sizes, counts and parse limits. Match on NUL-delimited entries and refuse symlink traversal, unmerged manifest inputs and path escape. Keep temporary paths private and close resources on deadline. |
| CLI → external provider | Pin and verify a trusted binary, pass fixed arguments, set working directory and allowlisted environment, restrict mounts, bound stdout/stderr and cancel the process group. Do not load project plugin/config, build or execute project code. |
| Docker client → daemon | Remote contexts, forwarded sockets and inherited configuration can redirect requests or expose secrets. Require a trusted local daemon endpoint, isolated client config and a minimal environment. Host and daemon integrity are prerequisites. |
| Daemon → scanner | Pin the image and disable pulls and container networking. Limit mounts, privileges and resources. Bound cleanup independently and report unverifiable removal. |
| Network → data | Scope TLS, host and allowed public identities. Keep credentials out by default. Bound pagination and response size, distinguish HTTP failures from empty data, and retain provenance. |
| Cache → review | Treat cached payloads as data, validate schema and expected scope, use digest and freshness, avoid symlink following and share immutable revisions across the two sides. |
| Review → terminal / JSON | Escape control characters, bound text and treat upstream prose as quoted data. Never interpret instructions in releases as commands or prompts. Keep JSON structurally escaped and local by default. |

An offline scanner flag is an application setting. Run the scanner on the local Docker runtime in a digest-pinned official image. Disable networking and implicit pulls and mount inputs read-only. The [runtime controls](specs/network-policy.md#local-docker-boundary) require validation before claiming isolation. A pre-commit hook can be skipped and its result covers only the captured inventory. See [network policy](specs/network-policy.md).
