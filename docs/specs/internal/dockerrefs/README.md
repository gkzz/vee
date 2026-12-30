# Dockerfile image references

[Approved Dockerfile comparison behavior](../../dockerfile.md) defines supported files and the meaning of a change. This package parses snapshot bytes and matches literal external image references without reading Git, resolving build arguments or contacting a registry.

## Contract

`InScope` identifies files named `Dockerfile` or `Dockerfile.*` at any depth. It excludes Dockerfile-specific `.dockerignore` files. `CompareDetailed` accepts one scoped file path and the before and after contents. A nil snapshot means the file is absent. It returns image changes and issues with any known stage alias. A change with an empty `Before` is an addition. A change with an empty `After` is a removal. `Compare` preserves the earlier API and reports whether the detailed result has any issues.

Ignore a UTF-8 BOM only at the start of the file. Parse `FROM` instructions only. Ignore comments, other instruction text and heredoc bodies. Accept an optional platform selector and stage alias. Omit `scratch` and references to earlier named stages. Mark coverage incomplete for unresolved images, malformed tags or digests, unsupported `FROM` syntax and unfinished line continuations. Keep the stage alias when known.

Match named stages by case-insensitive alias. A change to a named stage's image is one modification. An alias change is a removal and an addition. For unnamed stages, cancel identical literal images, then pair only a unique remaining before and after reference with the same repository. Ambiguous references remain separate removals and additions. Preserve the complete literal image reference, including registry, port, tag and digest.

An unresolved unnamed stage can hide unmatched unnamed images. Do not infer an edit from a unique repository match in that case. Named stages remain independent. A truncated snapshot cannot confirm an addition or removal that depends on absent data. It produces an issue with its stage alias when known and does not imply that a known dependency was removed or added. An issue without a stage identifies unresolved input whose stage could not be established. Repeated issues for the same stage are reported once.

## Tests

[`compare_test.go`](../../../../internal/dockerrefs/compare_test.go) covers file scope, named and unnamed stage matching, digest-only changes, registry ports, local stages, unresolved arguments and stage issues, additions, removals, alias changes, and ignored comments, commands, heredocs and `scratch`.
