# Network policy

The current [offline vulnerability slice](offline-vuln.md) uses [local Git reads](../../internal/staged/git.go) and [prepared evidence files](../../internal/evidence).

Default to local Git objects and local evidence. The [online OSV design](online-osv.md) uses invocation-scoped authorization for vulnerability queries. Make authorization explicit at invocation and scoped to destination and data. A repository file cannot grant permission for egress or external execution. Offline operations have no online fallback.

| Component | Access rules |
| --- | --- |
| Git | Read local objects with lazy fetch disabled. Missing objects are errors. |
| Go Module Proxy | Use the explicit [Go requirements](go-requirements.md#acquisition-and-acceptance), [version metadata](version-metadata.md#acquisition), or [retraction evidence](retraction.md) command for authorized public module coordinates. Retraction acquisition reads a module's version list and selected source `.mod`. Review reads the resulting files locally. |
| Go toolchain | Review uses staged declarations and supplied evidence. |
| Vulnerability lookup | Use the [online OSV profile](#online-osv-requests) for authorized exact targets. The retained offline review reads prepared local evidence. |
| GitHub API | Direct HTTPS to `api.github.com` for explicitly authorized public repositories. Use the [release command](#release-notes-acquisition) for anonymous release listings. |

Version metadata acquisition is a separate, explicit request to the Go Module Proxy. Its `.info` timestamp represents version creation according to the Proxy protocol. The Proxy may change the observation. The checksum database does not authenticate `.info` content. Review reads the acquired version evidence locally.

Retraction acquisition is also explicit. It fetches the complete `@v/list`, then the selected source version's `.mod` file. Both requests use the same module allowlist, `GOPRIVATE` exclusion, HTTPS transport, response limits, request timeouts and network deadline as other Go Module Proxy acquisition. The shared limit counts each HTTP request, including both requests for a module. Review reads the acquired retraction evidence locally. The version list can change after observation, so a negative result describes only that observation time. The Proxy content is not authenticated by the checksum database. See the [retraction evidence contract](retraction.md).

## Online OSV requests

For online vulnerability lookups, require explicit approval at invocation for HTTPS to `api.osv.dev` and for each public module and version. That approval also covers advisory IDs needed for comparison. Exclude private modules, including `GOPRIVATE` matches. Keep staged files, private coordinates and credentials local. Repository files cannot grant access. The [OSV client contract](internal/adapter/osv/README.md) defines request limits and redirect handling. See [ADR 0008](../adr/0008-osv-query-results.md) for the trust boundary.

## GitHub repository lookup

See the [GitHub client](internal/adapter/github/README.md) and [repository identifier](internal/githubrepo/README.md) package specifications for implementation and tests.

- The caller must grant network access to `api.github.com` for a specific repository it believes is public before calling the client. Repository settings cannot grant permission. Existing review and evidence commands have no GitHub client entry point.
- The caller selects anonymous or authenticated mode separately from network authorization. Anonymous mode skips credential lookup. Authenticated mode lazily finds `gh` in the user's trusted `PATH` and runs `gh auth token --hostname github.com`. The caller supplies the reviewed worktree root when available. vee skips relative entries and the current directory. It rejects any candidate whose path passes through the worktree, including intermediate symlink targets and alternate spellings of the same directory. GitHub CLI checks `GH_TOKEN` before `GITHUB_TOKEN`, then checks its saved credentials. vee never starts a login flow. Missing `gh` or failed credential lookup ends the operation without an anonymous retry. vee retains the credential in client memory only. HTTP 401 clears the credential used for that request if it still occupies the cache. The current lookup returns the error. The next lookup that needs a credential calls `gh` again.
- The client sends `GET /repos/{owner}/{repo}` over direct HTTPS with system TLS trust. It rejects redirects (including repository moves), ignores proxy variables and uses HTTP/1.1 to avoid HTTP/2 debug logging of authorization headers. It bounds the lookup to ten seconds including authentication, gives the credential subprocess up to three seconds, and limits credential stdout to 4 KiB and decoded HTTP bodies to 1 MiB. An earlier caller deadline takes precedence. Process cleanup has a bounded wait. On Unix, a canceled or expired credential lookup signals the dedicated `gh` process group. On other platforms, cancellation stops the direct process.
- The client checks repository names before credential lookup or HTTP. A successful result requires a matching name (case-insensitive), `visibility: public` and an explicit `private: false`. The client discards private or unknown responses, including any private metadata an authorized credential can see if visibility changed. The public result describes the observation at lookup time.
- Failures distinguish authentication, cancellation or timeout, transport, HTTP status, rate limiting, invalid or oversized responses, and unavailable public visibility. Diagnostics omit credentials, subprocess output, upstream error text and redirect destinations. The client leaves retries to the caller.

See the upstream [repository endpoint](https://docs.github.com/en/rest/repos/repos#get-a-repository), [rate limits](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api#exceeding-the-rate-limit) and [GitHub CLI environment](https://cli.github.com/manual/gh_help_environment).

### Verify the GitHub client

The default test suite uses fixture responses and runs a copy of the test executable as `gh`. Run this test from the repository root to permit an anonymous HTTPS lookup of the public `golang/go` repository.

```sh
VEE_TEST_GITHUB=1 go test ./internal/adapter/github -run '^TestGetRepositoryPublicAnonymousIntegration$' -count=1
```

### Release notes acquisition

`vee evidence release` makes bounded, anonymous HTTPS requests to fixed host `api.github.com` for explicitly allowed public repositories. The caller maps exact modules to repositories and separately permits modules with `--allow-module`. Mapping selects a destination and tag prefix. It does not grant network access. `GOPRIVATE` exclusions apply. The command cannot read private repositories or use GitHub credentials.

The client checks repository identity with `GetRepository`, then builds `/repos/{owner}/{repo}/releases` page requests. It follows neither pagination URLs nor redirects. Each run allows four repository lookups and five release-list pages per repository, with 10 releases per page. Each decoded response has a 1 MiB limit, for up to 24 requests and 24 MiB total response data. Network time is limited to 30 seconds. Repository lookup and each release listing have ten-second limits. Mapping input is limited to 1 MiB and 1,024 entries. Local release evidence is limited to 32 MiB. Review uses local files and staged Git data only.

Do not send module paths, staged bytes, Git references, or credentials in API requests. Evidence records acquisition provenance and distinguishes completed listings from bounded or failed partial listings. Missing GitHub Releases do not establish that a version has no changes. Release bodies remain untrusted text. See the [release notes contract](release-notes.md).
