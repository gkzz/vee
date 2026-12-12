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
| Provider → review | Known matching defects, incomplete output or a misleading success status can produce invalid observations. Require a validated profile. Surface limitations and reject invalid or incomplete required comparisons. |
| Cache → review | Treat cached payloads as data, validate schema and expected scope, use digest and freshness, and share immutable revisions across the two sides. Reject a symbolic link at the evidence file. The parent directories are trusted. |
| Review → terminal / JSON | Escape control characters, bound text and treat upstream prose as quoted data. Never interpret instructions in releases as commands or prompts. Keep JSON structurally escaped and local by default. |

The [execution profile](specs/network-policy.md#detector-isolation) is a trust boundary. Check input mapping, provider scope and the meaning of partial results. Offline flags constrain application behavior. Verify runtime isolation separately. For a Docker-based detector, check the daemon endpoint and host operations as well as the container. A pre-commit hook can be skipped and its result covers only the captured inventory. See [network policy](specs/network-policy.md).


## Go Module Proxy acquisition

`vee evidence go` sends exact module paths and versions to `proxy.golang.org` only when the caller supplies matching `--allow-module` flags. The caller must name public paths. The command skips matches from the process's `GOPRIVATE` environment variable. It ignores repository settings and uses direct HTTPS with the system trust store. It rejects redirects, sends no credentials, and bounds requests, duration and response size.

vee validates the returned manifest under the local Go Evidence contract. It trusts the proxy for the contents attributed to a version. The SHA-256 identifier identifies the bytes used in the review. Acquisition does not consult the Go checksum database or verify against `go.sum`. Keep the output path and its parent directories trusted and outside the worktree and Git metadata. See the [acquisition contract](specs/go-requirements.md#acquisition-and-acceptance).

`vee evidence version` sends exact target module paths and versions to `proxy.golang.org` for `.info` metadata under the same explicit module authorization and network bounds. It validates that the returned version matches the request and records the source URL and acquisition time. The optional Proxy `Time` reports version creation. The Go checksum database does not authenticate it. A missing timestamp leaves age unavailable. A malformed or future timestamp is diagnosed and does not produce a valid age. Treat this metadata as a review aid whose source may later return a different observation. The [version metadata contract](specs/version-metadata.md) defines the local evidence fields and offline review behavior.

`vee evidence retraction` sends an explicitly authorized module path to `proxy.golang.org` for its version list and selected source `.mod` file. Each request counts toward the bounded request total. Review validates the recorded list and source version, then evaluates the recorded `.mod` locally. The list observation can become stale as maintainers publish new versions or change retractions. Review marks evidence older than 24 hours unknown and labels any retained prior retraction as an earlier observation. Retraction rationale is untrusted upstream text, so reports bound its length and remove terminal control characters. Proxy responses are not authenticated by the checksum database. Keep the evidence file and its parent directory trusted. See the [retraction evidence contract](specs/retraction.md).

## GitHub repository lookup

The caller must grant permission to look up a specific public repository before the client sends its name to GitHub. Authenticated lookup sends a credential only to `api.github.com`. A repository can change visibility after authorization. The client returns metadata only when the response confirms public visibility and the requested identity.

Authenticated mode trusts the user's process environment, absolute `PATH` entries outside the reviewed worktree, and GitHub CLI configuration and credential store. vee runs the resolved executable with a fixed working directory at the filesystem root and fixed arguments. It passes the user environment with a filtered `PATH`, disables prompts and update checks, and clears GitHub host and repository overrides, proxy settings and debug settings. GitHub CLI or its credential store can perform its own operations, including network access during credential refresh. The vee HTTP restrictions apply to the vee client. See the [lookup contract](specs/network-policy.md#github-repository-lookup).

On Unix, vee uses a dedicated process group so cancellation reaches `gh` and helpers that stay in the group. Services outside the group have their own lifecycle.

## GitHub release notes

Treat release mappings and API response text as untrusted data. Check module and repository identities, bind evidence to the checked repository, apply the configured tag prefix, and check each release record when loading evidence. Build page requests from the fixed GitHub host, repository identity, and bounded page number. Never follow a pagination URL supplied in a response. Bound request count, page count, body size, total data, and duration. Anonymous requests avoid exposing saved credentials if repository visibility changes. Escape and limit release text in terminal and JSON reports. Listing completion describes the observed API pages. GitHub omits tags without Releases. See the [release notes contract](specs/release-notes.md) and [acquisition policy](specs/network-policy.md#release-notes-acquisition).
