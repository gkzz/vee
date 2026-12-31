# Manager checks

**Approved** in [Discussion #368](https://github.com/gkzz/vee/discussions/368#discussioncomment-20914984). See [ADR 0026](../../../development/adr/0026-manager-factory.md).

[NewChecks](../../../../internal/manager/manager.go) builds a fixed set of checks for one comparison. The zero settings enable no reference checks. Each check identifies its manager and kind, selects direct or supporting paths and evaluates captured input. A supporting path alone does not trigger evaluation.

The selector includes compiled custom managers in this fixed set. Their whole-path matchers determine which selected files each custom manager evaluates.

Pass the same repository-relative path and read-only snapshot bytes to each applicable check. A nil slice means the file is absent. Return changes and diagnostics in ascending order by manager and kind. Preserve the order within each check. Never suppress a check because another check selected the same path.

The [reference adapters](../../../../internal/manager/references.go) preserve [workflow](../workflowrefs/README.md) job IDs and [Dockerfile](../dockerrefs/README.md) stages. The factory does not read Git, parse CLI flags or render output.

[Factory tests](../../../../internal/manager/manager_test.go) cover settings isolation, overlap and diagnostic ownership. [Dependency tests](../../../../internal/dependencies_test.go) enforce package boundaries.
