# GitHub release notes

Release notes are an optional advisory for a staged Go dependency update. An explicit acquisition command reads public GitHub Releases and writes local evidence. Review loads that evidence without network access and evaluates it against the staged version interval. Release notes do not change vulnerability results, required checks, policy decisions, or exit status.

## Mapping and authorization

The caller maps exact Go module paths to GitHub `owner/repository` identities and tag prefixes. vee checks each repository with [`githubrepo`](internal/githubrepo/README.md). It does not infer repository names from module paths. A mapping selects the upstream source. It does not grant network access.

Schema 1 mapping files use this shape:

```json
{
  "schema": 1,
  "mappings": [
    {
      "module": "github.com/klauspost/compress",
      "repository": "klauspost/compress",
      "tag_prefix": ""
    }
  ]
}
```

Acquisition requires staged review inputs, an explicit per-module network allowlist, and a mapping file. Only explicitly allowed modules with an exact mapping and a public repository identity can be queried. Private paths identified by `GOPRIVATE` are skipped. The initial public command uses anonymous HTTPS requests to `api.github.com`, so it cannot read private repositories or draft releases. Repository mappings and staged files cannot grant network permission.

The client requests the fixed `/repos/{owner}/{repo}/releases` endpoint. It builds pagination from the page number and never follows a caller-provided URL. A run allows four repository lookups and five release-list pages per repository, with 10 releases per page. Each decoded response is limited to 1 MiB. A run makes at most 24 requests and receives at most 24 MiB. Repository lookup and each release listing have ten-second limits. Total network time is limited to 30 seconds. Evidence files are limited to 32 MiB. Mapping files are limited to 1 MiB and 1,024 entries. More than four repositories fail before any request or output. Redirects are rejected. Review makes no network requests.

## Acquisition and coverage

`vee evidence release --staged --allow-module MODULE --mapping FILE --out FILE` collects release observations for supported staged same-module version upgrades. Additions, removals, unsupported declarations, and unauthorized modules are skipped. The command reuses the staged snapshot, declaration selection, manifest correspondence, snapshot revalidation, evidence destination protection, and atomic output rules used by other evidence commands. It leaves the Git index and worktree unchanged and rejects a destination that would replace its mapping input.

Schema 1 has `modules` and `repositories` arrays. A module record binds a module path to a canonical repository identity and tag prefix, or records an eligible module whose mapping is missing. A repository record stores its canonical identity, optional repository ID, provider, source URL, acquisition time, page count, completion state, optional partial reason, and release observations. Each observation includes release ID, tag, title, body, `published_at`, draft and pre-release flags, and the HTML URL. GitHub `published_at` differs from Go Module Proxy version creation time. A release listing can change later.

Before a repository observation is accepted, acquisition validates it with the same constraints used when reading evidence. If a repository observation is invalid, acquisition records that repository as `invalid_response` with no accepted pages or releases. It still writes valid observations from other repositories and returns status 1. Review keeps strict validation and rejects invalid evidence files.

A completed release listing means all pages exposed within the bounded request finished successfully. The API excludes Git tags without an associated Release, and maintainers may publish intermediate module versions without creating GitHub Releases for them. The JSON `coverage` field distinguishes `evidence_missing`, `evidence_unavailable`, `repository_mapping_missing`, `partial_listing`, `no_release_in_range`, `target_release_missing`, `unsupported_upgrade`, and `listing_complete_target_found`. Partial listings include a `partial_reason`, such as `page_limit`, `repository_not_public`, `rate_limited`, `http_error`, `timeout`, `transport_error`, `response_too_large`, `invalid_response`, or `invalid_pagination`. Matching releases separately report `release_body_missing` when the body is empty. A partial result is never described as having no changes.

`listing_complete_target_found` means the bounded GitHub Release listing completed and a release matching the target version was found. Terminal output labels this state `GitHub listing complete; target release found`. The JSON `complete` boolean continues to describe whether the listing itself completed.

## Offline evaluation

For formal releases of the same module path, review uses the interval `Before < version <= After`, comparing Go versions with the existing module version rules. It applies the mapping's tag prefix exactly and excludes draft releases. It does not rely on GitHub's list order. Duplicate release observations are de-duplicated deterministically, and matching releases are shown in deterministic version order.

The initial supported case is an upgrade from one formal version to a later formal version. Pre-releases, pseudo-versions, `+incompatible` versions, downgrades, additions, removals, and module path changes are reported as unsupported for release range evaluation. A missing matching Release does not imply that the version has no changes. An absent release body is reported as unavailable text.

Acquisition returns status 1 when a target is skipped or a repository listing is partial. It still writes valid observations. Invalid invocation returns status 2, and an interrupt returns status 130. A run with no eligible or unsupported targets can return status 0. A complete listing with no matching release counts as successful retrieval. Review reports the coverage gap.

Terminal and JSON reports include matching release versions, titles, publication times, bounded body text, upstream links, provenance, and coverage. Terminal output removes control characters and limits displayed text. Review JSON shows at most 500 sanitized Unicode runes of each release body and sets `body_truncated` when content is omitted. Both JSON and terminal output append an ellipsis after the 500-rune excerpt when the sanitized body is longer. The terminal also states that the excerpt was truncated. The evidence file keeps the full body returned by GitHub. Release notes do not change vulnerability, Go directive, version metadata, or retraction evidence.

## Acceptance

- Verify mapping validation, module authorization, `GOPRIVATE` exclusion, public repository checks, anonymous requests, pagination bounds, transport failures, rate limits, and partial coverage.
- Verify release selection across interval boundaries, tag prefixes, unordered pages, duplicate tags, drafts, pre-releases, empty bodies, and unsupported update types.
- Verify schema and record validation, protected atomic output, provenance, and offline evaluation from local evidence.
- Verify terminal and JSON output with hostile and oversized release text, including bodies of 500 and 501 characters, empty bodies, missing evidence, and independent review results.
- Verify snapshot revalidation and unchanged Git state, including alternate-index use.
- Use checked-in public release metadata in ordinary tests. Fixture bodies are paraphrased and are not presented as exact upstream text. Keep live public API checks opt-in.

## Verification

The [GitHub package tests](internal/adapter/github/README.md), [evidence tests](internal/evidence/README.md), [CLI tests](internal/cli/README.md), and [review tests](internal/review/README.md) cover transport, mapping and evidence validation, staged acquisition, range evaluation, and output. The CLI fixtures use public release IDs, tags, publication times, and links observed on 2026-12-12. Fixture bodies are paraphrased and do not reproduce complete upstream notes. The regression tests verify that an invalid repository observation does not discard valid observations from other repositories, that coverage names the completed listing and found target precisely, and that truncated review bodies are marked.

An opt-in live run on 2026-12-12 queried public APIs and then reviewed the acquired files offline. The fsnotify v1.6.0 to v1.8.0 staged update listed 32 releases over four pages and showed [v1.7.0](https://github.com/fsnotify/fsnotify/releases/tag/v1.7.0) and [v1.8.0](https://github.com/fsnotify/fsnotify/releases/tag/v1.8.0). The listing completed. The [klauspost/compress v1.18.1 to v1.18.2](https://github.com/klauspost/compress/releases/tag/v1.18.2) update received 50 entries over five pages and hit `page_limit`; it still showed v1.18.2 and marked the listing partial. A vee dependency update from `golang.org/x/mod` v0.42.0 to v0.43.0 had a complete `golang/mod` listing with no Releases in the range, reported as `no_release_in_range`.

Acquisition returned status 1 because the compress listing was partial. Review returned status 3 because vulnerability evidence was unavailable. Release notes remained visible and did not alter that policy result. SHA-256 checks of the Git index and worktree `go.mod` matched before and after acquisition and review. These live results describe observations made at the stated time. Ordinary tests use checked-in fixtures and do not call GitHub.
