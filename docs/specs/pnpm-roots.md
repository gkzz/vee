# Selected pnpm roots

**Approved** in [Discussion #261](https://github.com/gkzz/vee/discussions/261#discussioncomment-20788528).
[Issue #264](https://github.com/gkzz/vee/issues/264) tracks implementation.
This contract covers the non-blocking research Action and local summary.
The product CLI and JSON contracts stay unchanged.

## Inputs and ownership

Inspect the repository root, `tests/` and `.github/actions/publish-worker/`
at one unique merge base and the head. In each directory pair `package.json`
with its own `pnpm-lock.yaml`. Inspect both even for lock-only edits. Read
regular Git blobs locally. Never follow symlinks, install packages from the
reviewed project or borrow a parent lockfile. Require a single local importer
(`.`) per lockfile. This experiment assumes independent package roots.
It does not infer workspace membership. Defer shared ownership to
[#183](https://github.com/gkzz/vee/issues/183).

Ignore pairs absent on both sides. Distinguish a whole pair addition or
removal from an incomplete pair. Treat a move between selected roots as
removal and addition. If nothing applies, report no applicable inputs.

## Independent outcomes

- A confirmed addition, removal or byte change to either file makes inputs
  changed. Otherwise report unchanged only if every input was inspected
  and matched. Any remaining uncertainty makes the result indeterminate.
- Compare reachable versions within each usable pair. Keep the
  [single-document boundary](../../research/pnpm/testdata/documents/README.md)
  and the [traversal bounds](#graph-comparison-bounds).
  Missing history, unsafe or incomplete pairs, ambiguous ownership and new
  or removed pairs leave gaps.
- Coverage is complete if all applicable pairs compare fully. With gaps,
  coverage is partial if any path compares and unavailable otherwise.
  Keep individual reasons local.
- Public output uses fixed wording for the selected roots only. Show both
  outcomes together. Never infer repository-wide equality or zero changes
  from missing coverage. Keep paths and diagnostics private.
- Log the selected input state and graph coverage together in the Action
  log. Keep counts in the opt-in summary only. Distinguish a failed
  comparison command from a failed summary write without printing raw
  errors. Preserve the comparison exit status in either case.
- Hide counts by default. When enabled, sum matched changes after applying
  the existing counting rules within each pair. Label partial totals as
  covering matched paths only.

## Graph comparison bounds

Accept lockfiles with one YAML document, format 9.0 and one importer. Reject YAML aliases, empty documents, duplicate keys, symlinks and blobs larger than 16 MiB. Stop traversal after 100 levels or 50,000 edges per side. Missing snapshots, conflicting references and paths present on only one side leave coverage gaps. Counts include matched paths only.

Count each transitive change once per package and version pair within a root. Sum the counts across roots. If either version is invalid or both have equal SemVer precedence, count the change with unknown direction. Omit zero counts for unknown direction.

## Acceptance cases

| Input | Expected result |
| --- | --- |
| [Recorded corp addition](https://github.com/gkzz/vee/discussions/261) | One new pair, two matching pairs. Inputs changed, coverage unavailable. |
| Nested lock alone changes | Attribute the change to its own root even when the root lock matches. |
| Only the manifest changes | Inputs changed even with no resolved version change. |
| All selected files match | Inputs unchanged. Coverage complete for fully supported pairs, unavailable if all locks are unsupported. |
| One input cannot be inspected | Inputs indeterminate unless another change is confirmed. |
| One downgrade and one unsupported root | Preserve the downgrade with partial coverage. |
| Missing lock, orphan lock, symlink or ambiguous owner | Leave a coverage gap. Never substitute another root. |
| Same transition in two independent roots | Count twice with counts enabled. |
