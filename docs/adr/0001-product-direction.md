# ADR 0001. Review staged dependency changes

Status — Proposed, 2026-12-07.

Choose staged Go module review as the first workflow. It puts a report where developers have a concrete decision and an exact Git baseline. Dashboard-driven and pre-upgrade inspection require additional inputs. Release history, advisory transitions and Go requirements share one report. Make pre-commit the primary use case. The fixed default policy fails closed for required checks and collects supporting evidence on a best-effort basis. Revalidate the captured inputs before allowing a commit. Run vee as an independent hook step so a Secretlint no-op cannot skip a staged dependency review. See [MVP](../specs/mvp.md) and [hook integration](../specs/cli.md#pre-commit-integration).

Limit workspace review to the captured repository-root workspace and its declared members. This makes reviews reproducible from the two Git snapshots and keeps full Go workspace discovery and module selection outside the MVP. See [supported workspace semantics](../specs/mvp.md#supported-workspace-semantics).
