# Domain model

vee compares dependency declarations from Git snapshots.

- A **snapshot** is HEAD and the selected index, or a merge base and target commit.
- A **manifest** is a regular `go.mod`, `package.json` or supported mise configuration file at a repository-relative path.
- A **requirement change** or **dependency change** records the declaration before and after comparison. A missing value means an addition or removal.
- A **diagnostic** describes why some input could not be compared completely.

Within a matched file pair, vee matches names in the same declaration type first. A unique transition between Go declaration types or npm sections can produce one modification. A type change can leave the value unchanged. The npm sections are `dependencies` and `devDependencies`. mise tool entries use the `tools` declaration type. Their requested versions come from strings or [supported tool tables](specs/mise.md#tool-tables). Exact numeric `x.y.z` values have an ordered result for npm and mise. Other distinct npm and mise values have unknown ordering. Go uses semantic version ordering.

vee reports declared values. It does not infer selected graph versions, security status or upgrade safety. See the [comparison specifications](specs/README.md).
