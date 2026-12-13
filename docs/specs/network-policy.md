# Network policy proposal

The current [offline vulnerability slice](offline-vuln.md) uses [local Git reads](../../internal/staged/git.go) and [prepared evidence files](../../internal/evidence).

Default to local Git objects and local evidence. The [online OSV design](online-osv.md) uses invocation-scoped authorization for vulnerability queries. Online CLI integration is pending. Make authorization explicit at invocation and scoped to destination and data. A repository file cannot grant permission for egress or external execution. Offline operations have no online fallback.

| Component | MVP pathway |
| --- | --- |
| Git | Read local objects with lazy fetch disabled. Missing objects are errors. |
| Go Module Proxy | Use the explicit [Go requirements](go-requirements.md#acquisition-and-acceptance), [version metadata](version-metadata.md#acquisition), or [retraction evidence](retraction.md) command for authorized public module coordinates. Retraction acquisition reads a module's version list and selected source `.mod`. Review reads the resulting files locally. |
| Go toolchain | Read opted-in local cache metadata for enrichment. A detector that invokes Go needs a separate validated execution profile before it can be supported. |
| Vulnerability lookup | Use the [online OSV profile](#online-osv-requests) for authorized exact targets. The retained offline review reads prepared local evidence. |
| GitHub API | Direct HTTPS to `api.github.com` for explicitly authorized public repositories. The internal client supports repository metadata. Release acquisition is planned. |
| Bomly and other tools | No invocation during the MVP. |

Version metadata acquisition is a separate, explicit request to the Go Module Proxy. Its `.info` timestamp represents version creation according to the Proxy protocol. The Proxy may change the observation. The checksum database does not authenticate `.info` content. The current review command reads the acquired evidence locally.

Retraction acquisition is also explicit. It fetches the complete `@v/list`, then the selected source version's `.mod` file. Both requests use the same module allowlist, `GOPRIVATE` exclusion, HTTPS transport, response limits, request timeouts and network deadline as other Go Module Proxy acquisition. The shared limit counts each HTTP request, including both requests for a module. The current review command makes no network requests. The version list can change after observation, so a negative result describes only that observation time. The Proxy content is not authenticated by the checksum database. See the [retraction evidence contract](retraction.md).

## Online OSV requests

For online vulnerability lookups, require explicit approval at invocation for HTTPS to `api.osv.dev` and for each public module and version. That approval also covers advisory IDs needed for comparison. Exclude private modules, including `GOPRIVATE` matches. Keep staged files, private coordinates and credentials local. Repository files cannot grant access. The [OSV client contract](internal/osv/README.md) defines request limits and redirect handling. See [ADR 0008](../adr/0008-osv-query-results.md) for the trust boundary.

## GitHub repository lookup

See the [GitHub client](internal/github/README.md) and [repository identifier](internal/githubrepo/README.md) package specifications for implementation and tests.

- The caller must grant network access to `api.github.com` for a specific repository it believes is public before calling the client. Repository settings cannot grant permission. Existing review and evidence commands have no GitHub client entry point.
- The caller selects anonymous or authenticated mode separately from network authorization. Anonymous mode skips credential lookup. Authenticated mode lazily finds `gh` in the user's trusted `PATH` and runs `gh auth token --hostname github.com`. The caller supplies the reviewed worktree root when available. vee skips relative entries and the current directory. It rejects any candidate whose path passes through the worktree, including intermediate symlink targets and alternate spellings of the same directory. GitHub CLI checks `GH_TOKEN` before `GITHUB_TOKEN`, then checks its saved credentials. vee never starts a login flow. Missing `gh` or failed credential lookup ends the operation without an anonymous retry. vee retains the credential in client memory only. HTTP 401 clears the credential used for that request if it still occupies the cache. The current lookup returns the error. The next lookup that needs a credential calls `gh` again.
- The client sends `GET /repos/{owner}/{repo}` over direct HTTPS with system TLS trust. It rejects redirects (including repository moves), ignores proxy variables and uses HTTP/1.1 to avoid HTTP/2 debug logging of authorization headers. It bounds the lookup to ten seconds including authentication, gives the credential subprocess up to three seconds, and limits credential stdout to 4 KiB and decoded HTTP bodies to 1 MiB. An earlier caller deadline takes precedence. Process cleanup has a bounded wait. On Unix, a canceled or expired credential lookup signals the dedicated `gh` process group. On other platforms, cancellation stops the direct process.
- The client checks repository names before credential lookup or HTTP. A successful result requires a matching name (case-insensitive), `visibility: public` and an explicit `private: false`. The client discards private or unknown responses, including any private metadata an authorized credential can see if visibility changed. The public result describes the observation at lookup time.
- Failures distinguish authentication, cancellation or timeout, transport, HTTP status, rate limiting, invalid or oversized responses, and unavailable public visibility. Diagnostics omit credentials, subprocess output, upstream error text and redirect destinations. The client leaves retries to the caller.

See the upstream [repository endpoint](https://docs.github.com/en/rest/repos/repos#get-a-repository), [rate limits](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api#exceeding-the-rate-limit) and [GitHub CLI environment](https://cli.github.com/manual/gh_help_environment).

### Verify the GitHub client

The default test suite uses fixture responses and runs a copy of the test executable as `gh`. Run this test from the repository root to permit an anonymous HTTPS lookup of the public `golang/go` repository.

```sh
VEE_TEST_GITHUB=1 go test ./internal/github -run '^TestGetRepositoryPublicAnonymousIntegration$' -count=1
```

### Release notes acquisition

`vee evidence release` makes bounded, anonymous HTTPS requests to fixed host `api.github.com` for explicitly allowed public repositories. The caller maps exact modules to repositories and separately permits modules with `--allow-module`. Mapping selects a destination and tag prefix. It does not grant network access. `GOPRIVATE` exclusions apply. The command cannot read private repositories or use GitHub credentials.

The client checks repository identity with `GetRepository`, then builds `/repos/{owner}/{repo}/releases` page requests. It follows neither pagination URLs nor redirects. Each run allows four repository lookups and five release-list pages per repository, with 10 releases per page. Each decoded response has a 1 MiB limit, for up to 24 requests and 24 MiB total response data. Network time is limited to 30 seconds. Repository lookup and each release listing have ten-second limits. Mapping input is limited to 1 MiB and 1,024 entries. Local release evidence is limited to 32 MiB. Review uses local files and staged Git data only.

Do not send module paths, staged bytes, Git references, or credentials in API requests. Evidence records acquisition provenance and distinguishes completed listings from bounded or failed partial listings. Missing GitHub Releases do not establish that a version has no changes. Release bodies remain untrusted text. See the [release notes contract](release-notes.md).

## Manual scanner preparation

The scanner preparation and isolation sections below describe the earlier local detector proposal.

Document how to get and verify the pinned detector and prepare its DB and any other required inputs outside review. Record DB origin, revision, digest, acquisition time and provider compatibility. Verify the expected layout and integrity before use. These checks establish local input integrity. Upstream advisory accuracy and completeness remain separate. Promote immutable DB revisions atomically and let each invocation pin one revision. vee does not provide a preparation or update command in the MVP. Allow prepositioned release and Go metadata bundles keyed by exact version and mapping identity. Enforce size and age limits, restrictive permissions and atomic updates. Missing or expired entries surface as coverage/freshness issues.

## Detector isolation

Pin executable and environment inputs, keep staged bytes and private names local, and disable dependency downloads, credential use and external execution paths. A local advisory DB controls only advisory traffic. Check whether a candidate invokes Go tooling, module resolution, toolchain selection, external drivers or telemetry. Prepare required inputs separately and test prohibited side effects. Application flags and environment settings constrain known behavior. A claim of enforced network isolation requires validation of the OS or runtime boundary. A different runtime profile requires an explicit design decision before adoption.

## Local Docker boundary

For a Docker-based provider, start with Docker Engine on Linux over an explicitly trusted local Unix socket. Test rootless and Docker Desktop profiles separately before supporting them. A socket path alone cannot establish locality behind a proxy. Trust the user-selected local runtime and host configuration. Reject remote, forwarded, ambiguous or unsupported endpoints before sending scan inputs. Resolve a trusted Docker executable outside the repository and use a fixed working directory and direct arguments. Only trusted defaults or user-owned settings can select the executable and endpoint.

Use the same explicit endpoint and isolated private client config for every command. Allowlist the environment. Ignore inherited `DOCKER_HOST`, `DOCKER_CONTEXT` and `DOCKER_CONFIG`. Ignore inherited TLS settings and client headers. Do not load default contexts, proxy config, registry credentials or credential helpers. Do not pass credentials or proxy variables to the scanner. Context selection can redirect daemon traffic and client config can inject proxy variables. Container network controls apply after the daemon connection. See [Docker CLI](https://docs.docker.com/reference/cli/docker/), [contexts](https://docs.docker.com/engine/manage-resources/contexts/) and [client proxies](https://docs.docker.com/engine/cli/proxy/).

Require the validated official image version, digest and platform locally. Set `--network none` and `--pull=never` and use verified scanner offline mode. Use read-only mounts for minimal generated snapshot input and the selected DB revision. Exclude the Docker socket, worktree, home and credentials. Use a nonprivileged container with a read-only root filesystem and bounded scratch space if needed. Bound CPU, memory, PIDs, output and runtime. Refuse unvalidated runtime profiles.

### Lifecycle and cancellation

Reserve a unique container name and ownership label before create. Create separately from start, record the returned ID, and check cancellation before start. On completion, timeout or interrupt, reconcile by ID or reserved name and label on the same endpoint. Use a separate bounded cleanup context to stop and remove only the owned container and verify its absence. Check for late creation after an interrupted create request. Terminating the CLI or getting a single missing-container response while create is unresolved does not prove cleanup. If cleanup cannot be verified within the deadline, report the failure and local container reference. Keep trustworthy observations and mark the required execution incomplete. A handled user interrupt retains its dedicated exit status.

Docker is a dependency only for a provider that uses this profile. Skip runner initialization with an empty execution plan. An unavailable or unsafe runtime, missing image or DB, or failed execution leaves affected required checks incomplete. Continue the diff and independent supporting evidence where core inputs remain valid. See [CLI exit status](cli.md#default-policy-and-exit-status).

See [OSV-Scanner offline mode](https://google.github.io/osv-scanner/usage/offline-mode/), [Go private modules](https://go.dev/ref/mod#private-modules), and [Docker none networking](https://docs.docker.com/engine/network/drivers/none/).
