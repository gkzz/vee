# Network policy proposal

Default to local Git objects and local evidence. Make authorization explicit at invocation and scoped to destination and data. A repository file cannot authorize egress or external execution. Offline operations have no online fallback.

| Component | MVP pathway |
| --- | --- |
| Git | Read local objects with lazy fetch disabled. Missing objects are errors. |
| Go toolchain | No invocation during review. Read opted-in local cache metadata. |
| OSV-Scanner | Digest-pinned official Docker image with `--network none` and `--pull=never`, an explicit offline DB, and read-only input mounts. No downloads during review. |
| GitHub Releases | Optional HTTPS to the configured provider for explicitly mapped public upstream repositories. Send only owner/repo and pagination parameters. |
| Bomly and other tools | No invocation during the MVP. |

`--allow-network` permits use of the optional release transport once a user-owned mapping explicitly binds the module path to the approved public GitHub owner/repository and applicable tag prefix. The mapping affects release lookup only. This flag cannot change scanner isolation or authorize DB or image downloads. Apply private Go path rules before preparing requests, supplement them with an explicit public allowlist, and skip unknown visibility. Do not transmit module paths, staged bytes, Git refs, or git credentials to the release service. Use a bounded HTTPS client with an explicit host, no arbitrary redirects, sanitized errors and no implicit credential forwarding. Validate pagination links before following. Record enabled providers and attempted destinations in local diagnostics. Keep cache and report publication separate.

Document how to acquire and verify the digest-pinned official image and prepare the Go OSV DB outside the review using the provider’s supported workflow. Record origin, digest, and acquisition time for the DB, promote immutable DB revisions atomically, and let each invocation pin one revision. vee does not provide a preparation or update command in the MVP. Allow prepositioned release/Go metadata bundles keyed by exact version and mapping identity, with size and age limits, restrictive permissions and atomic updates. Missing or expired entries surface as coverage/freshness issues.

Scanner flags and Go environment variables configure application behavior. OS-level no-network enforcement additionally covers unexpected subprocess behavior. Use a local Docker runtime with tested isolation and restricted mounts. With planned targets and an unavailable runtime, image, or DB, return a partial review with incomplete-check status. Skip runner initialization when there are no planned targets. Future Go tooling evaluation must account for GOENV, GOPROXY, GOPRIVATE, GONOPROXY, GONOSUMDB, GOSUMDB, GOTOOLCHAIN, GOPATH/module cache and VCS credential helpers.

See [OSV-Scanner offline mode](https://google.github.io/osv-scanner/usage/offline-mode/), [Go private modules](https://go.dev/ref/mod#private-modules), and [Docker none networking](https://docs.docker.com/engine/network/drivers/none/).
