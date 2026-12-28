---
name: tdd
description: Use specification-driven TDD to implement vee features, fix bugs, create or update behavioral specifications, and review specification and test coverage.
---

# Specification-driven TDD

1. Identify the observable behavior in the [specifications](../../../docs/specs/README.md) and establish acceptance criteria before implementation.
2. Follow the [TDD cycle](../../../docs/development/tdd.md#development-cycle) and choose the appropriate [verification level](../../../docs/development/testing.md#verification-levels). Include prohibited side effects in assertions where relevant.
3. Trace each contract through implementation, tests, and observed results using the [coverage review](../../../docs/development/tdd.md#specification-coverage-review). Record Red and Green only when observed and state the limits of fake and real-provider checks.
