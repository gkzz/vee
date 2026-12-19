# Compare package.json declarations

**Approved** in [Discussion #117](https://github.com/gkzz/vee/discussions/117).

## Inputs

Both [staged](staged-diff.md) and [revision](revision-diff.md) comparisons include changed regular `package.json` files at any depth. Apply the [snapshot protections](git-snapshot.md), including shared staged limits, to both ecosystems. Do not run a package manager or read lockfiles for dependency changes.

Compare only `dependencies` and `devDependencies`. Each section, if present, must be an object with string values. Reject malformed JSON, a non-object root, duplicate keys, invalid UTF-8 and unpaired UTF-16 surrogate escapes. On failure exit 1 with a diagnostic on stderr and empty stdout. For nonregular files or obscured paths, use the existing incomplete comparison diagnostics and keep confirmed changes elsewhere.

## Changes and output

- Apply the [shared declaration matching rules](staged-diff.md#how-vee-matches-declarations). Within matched files, a unique transition between `dependencies` and `devDependencies` is one modified row. A move across paths produces a removal and an addition. Ignore other fields and unchanged declarations.
- Report missing keys as additions or removals. Preserve empty strings. In text, quote empty values, values with surrounding whitespace and values containing double quotes or the arrow separator (`→`). Escape embedded quotes so literal quotes remain distinct from an empty string. Order two exact numeric `x.y.z` versions by component. Each component allows zero or a positive integer without leading zeros. For other edits preserve both values and report `unknown`. This alone keeps the comparison complete.
- Sort by path, section and name. Use the destination section for a matched move and the source section for a removal. Include the section in text. A complete empty comparison prints `No dependency changes.`
- In [JSON v1](staged-diff.md#json-v1), npm rows use `manager` equal to `npm`, the package key as `depName` and the section as `depType` on each present side. Use null only for missing entries. Go rows use `manager` equal to `gomod`.
