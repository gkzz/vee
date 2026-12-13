# ADR 0004. Default to local inputs

Status — Proposed, 2026-12-07.

[ADR 0005](0005-delegate-vulnerability-detection.md) proposes replacing the provider-specific assumptions below.

This is an earlier local-provider proposal. The current network authorization rules are in [ADR 0007](0007-online-review-flow.md), [ADR 0008](0008-osv-query-results.md), and the [network policy](../specs/network-policy.md). The Docker image and disabled container networking described below do not govern online OSV reviews.

Default review reads local Git objects and local provider inputs. Permit provider-scoped HTTPS only with explicit invocation authorization and a user-owned public upstream mapping. Use a trusted local Docker daemon, isolated client configuration, restricted mounts and bounded cleanup. Use a pre-positioned official image pinned by digest. Disable container networking and implicit pulls. Document image and DB preparation separately. Unavailable scanner prerequisites leave affected required checks incomplete. See [network policy](../specs/network-policy.md).

Verify the daemon connection independently of container networking. Start validation with Linux Docker Engine on an explicitly trusted local Unix socket. Refuse unsupported endpoints and report any container whose removal cannot be verified after cancellation. See [local Docker boundary](../specs/network-policy.md#local-docker-boundary).
