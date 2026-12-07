# Network policy proposal

Default to local Git objects and local evidence. Make authorization explicit at invocation and scoped to destination and data. A repository file cannot authorize egress or external execution. Offline operations have no online fallback.

| Component | MVP pathway |
| --- | --- |
| Git | Read local objects with lazy fetch disabled. Missing objects are errors. |
| Go toolchain | No invocation during review. Read opted-in local cache metadata. |
| OSV-Scanner | Digest-pinned official Docker image with `--network none` and `--pull=never`, an explicit offline DB, and read-only input mounts. No downloads during review. |
| GitHub Releases | Optional HTTPS to the configured provider for explicitly mapped public upstream repositories. Send only owner/repo and pagination parameters. |
| Bomly and other tools | No invocation during the MVP. |

`--allow-network` permits optional release lookups with an explicit user-owned mapping. The mapping binds the module path to the approved public GitHub owner and repository and the applicable tag prefix. The mapping affects release lookup only. This flag cannot change scanner isolation or authorize DB or image downloads. Apply private Go path rules before preparing requests. Require an explicit public allowlist and skip unknown visibility. Do not transmit module paths, staged bytes, Git refs, or git credentials to the release service. Use a bounded HTTPS client with an explicit host and sanitized errors. Reject arbitrary redirects and implicit credential forwarding. Validate pagination links before following. Record enabled providers and attempted destinations in local diagnostics. Keep cache and report publication separate.

## Manual scanner preparation

Document how to acquire and verify the digest-pinned official image outside the review. Explain how to prepare the Go OSV DB outside the review using the provider’s supported workflow. Record DB origin, digest and acquisition time. Promote immutable DB revisions atomically and let each invocation pin one revision. vee does not provide a preparation or update command in the MVP. Allow prepositioned release and Go metadata bundles keyed by exact version and mapping identity. Enforce size and age limits, restrictive permissions and atomic updates. Missing or expired entries surface as coverage/freshness issues.

## Local Docker boundary

Start with Docker Engine on Linux over an explicitly trusted local Unix socket. Validate rootless and Docker Desktop profiles separately before supporting them. A socket path alone cannot establish locality behind a proxy. Trust the user-selected local runtime and host configuration. Reject remote, forwarded, ambiguous or unsupported endpoints before sending scan inputs. Resolve a trusted Docker executable outside the repository and use a fixed working directory and direct arguments. Only trusted defaults or user-owned settings can select the executable and endpoint.

Use the same explicit endpoint and isolated private client config for every command. Allowlist the environment. Ignore inherited `DOCKER_HOST`, `DOCKER_CONTEXT` and `DOCKER_CONFIG`. Ignore inherited TLS settings and client headers. Do not load default contexts, proxy config, registry credentials or credential helpers. Do not pass credentials or proxy variables to the scanner. Context selection can redirect daemon traffic and client config can inject proxy variables. Container network controls apply after the daemon connection. See [Docker CLI](https://docs.docker.com/reference/cli/docker/), [contexts](https://docs.docker.com/engine/manage-resources/contexts/) and [client proxies](https://docs.docker.com/engine/cli/proxy/).

Require the validated official image version, digest and platform locally. Set `--network none` and `--pull=never` and use verified scanner offline mode. Use read-only mounts for minimal generated snapshot input and the selected DB revision. Exclude the Docker socket, worktree, home and credentials. Use a nonprivileged container with a read-only root filesystem and bounded scratch space if needed. Bound CPU, memory, PIDs, output and runtime. Refuse unvalidated runtime profiles.

### Lifecycle and cancellation

Reserve a unique container name and ownership label before create. Create separately from start, record the returned ID, and check cancellation before start. On completion, timeout or interrupt, reconcile by ID or reserved name and label on the same endpoint. Use a separate bounded cleanup context to stop and remove only the owned container and verify its absence. Check for late creation after an interrupted create request. Terminating the CLI or getting a single missing-container response while create is unresolved does not prove cleanup. If cleanup cannot be verified within the deadline, report the failure and local container reference. Retain trustworthy observations and mark the required execution incomplete. A handled user interrupt retains its dedicated exit status.

Docker is a vulnerability provider dependency. Skip runner initialization with an empty execution plan. An unavailable or unsafe runtime, missing image or DB, or failed execution leaves affected required checks incomplete. Continue the diff and independent supporting evidence where core inputs remain valid. See [CLI exit status](cli.md#default-policy-and-exit-status).

See [OSV-Scanner offline mode](https://google.github.io/osv-scanner/usage/offline-mode/), [Go private modules](https://go.dev/ref/mod#private-modules), and [Docker none networking](https://docs.docker.com/engine/network/drivers/none/).
