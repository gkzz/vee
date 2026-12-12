# Specification-driven TDD

## Development cycle

1. **Specification.** Identify an observable behavior in the [specification index](specs/README.md). Resolve ambiguity before implementation. State the conditions, outputs and failure behavior. Specify expected side effects and actions that must never occur.
2. **Red.** Write a focused test with expectations derived from the contract. Run it and confirm the intended behavioral assertion fails. A compilation error, missing fixture, or unavailable tool cannot establish behavioral Red.
3. **Green.** Make the smallest implementation change that meets the contract and rerun the test. Resolve disagreements among the specification, implementation, and test explicitly. Preserve assertions and expected values unless a contract change justifies editing them.
4. **Refactor.** Simplify while preserving behavior, then rerun affected tests.
5. **Verification.** Run the applicable checks from the [development guide](development.md). Record commands, conditions, and observed results. Record Red and Green only when the tests actually ran at those stages.
6. **Specification coverage review.** Trace the contract through the implementation and tests to the observed result.

For behavior-preserving refactoring, use existing regression checks or add targeted coverage for a concrete gap. For documentation-only work, use document checks. Neither workflow needs a manufactured Red.

## Illustrative example

In this example, run the review in default offline mode. A staged dependency update requires vulnerability evidence, but the offline database is unavailable. Opt-in release lookups with `--allow-network` are outside the scope of this example. See the [network policy](specs/network-policy.md). The [default policy](specs/cli.md#default-policy-and-exit-status) requires an incomplete result, a block decision, and exit status 3. Assert the missing DB reason and recovery guidance. Also assert zero network requests and unchanged index and worktree content. This example describes expected behavior and has not been run. Once a regression test exists, record the outcome for the cases it exercises. A test-first claim requires observed Red and Green runs.

## Specification coverage review

For each behavior in scope, record the contract section and implementation entry point. Record the test and assertion, [verification level](testing.md#verification-levels) and observed result. Identify remaining gaps. Distinguish unimplemented behavior, missing tests, intentional exclusions, and checks that could not run. Record which assumptions remain upstream or environment dependent.

When starting from a Go package, use its matching [package specification](specs/internal/README.md) to find the product contract and its tests. Keep acceptance criteria with the authoritative contract. Update those criteria and their tests together when the behavior changes.
