---
name: vee-release
description: Check vee release readiness, propose a version or open a release PR locally.
---

# Prepare a vee release

1. Follow the [readiness checks](../../../docs/development/release.md#before-making-changes). Report the proposed version and blockers. Stop here for a readiness request.
2. When asked to create a PR, check the [local signing prerequisites](../../../docs/development/release.md#open-a-release-pr-locally) and run `make release-pr SEMVER=patch` with the chosen increment (`patch`, `minor` or `major`). Let [release-pr.sh](../../../utils/release/release-pr.sh) check the candidate, generate notes and open the PR.
3. Confirm GitHub marks the first VERSION commit **Verified**. If signing fails, fix the signer before retrying. Never retry unsigned. Report the PR URL, version and CI results, including pending checks. Stop without merging. A maintainer approves publication by merging the PR. GitHub Actions creates the tag and publishes the release.
