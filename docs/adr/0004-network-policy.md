# ADR 0004. Default to local inputs

Status — Proposed, 2026-12-07.

Default review reads local Git objects and local provider inputs. Permit provider-scoped HTTPS only with explicit invocation authorization and a user-owned public upstream mapping. Run the scanner from a pre-positioned digest-pinned official image in Docker with networking and implicit pulls disabled. Document image and DB preparation separately. Unavailable scanner prerequisites produce an incomplete-check status for a nonempty plan. See [network policy](../specs/network-policy.md).
