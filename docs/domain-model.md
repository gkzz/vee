# Domain model

vee compares dependency declarations in Go manifests captured from Git snapshots.

- A **snapshot** is either HEAD and the selected index, or a resolved merge base and target commit.
- A **manifest** is a regular `go.mod` file at a repository-relative path.
- A **requirement change** identifies a module and its before and after version strings. An absent version indicates an addition or removal.
- A **diagnostic** identifies a condition that prevents a complete comparison, such as ambiguous manifest correspondence.

The comparison reports declared versions. It does not infer selected graph versions, security status or upgrade safety. See the [comparison specifications](specs/README.md) for observable behavior.
