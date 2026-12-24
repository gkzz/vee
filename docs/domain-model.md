# Domain model

vee compares dependency declarations from Git snapshots.

- A **snapshot** captures one side of a comparison. The two sides are HEAD and the selected index, or a merge base and a target commit.
- A **manifest** is a regular `go.mod`, `package.json` or supported mise configuration file at a repository-relative path.
- A **requirement change** or **dependency change** records the declaration before and after comparison. A missing value means an addition or removal.
- A mise **requested version** is the value declared in a configuration file. A **locked version** is the recorded resolution in its paired lockfile.
- A **grouped update** combines the request and lock changes for one tool within one [mise pair](specs/mise-lock.md#root-level-grouping). A tool can appear in more than one pair.
- A **diagnostic** describes why some input could not be compared completely.

See [declaration matching](specs/staged-diff.md#how-vee-matches-declarations) for type transitions and [version ordering](specs/staged-diff.md#acceptance-criteria) for upgrade and downgrade classification.
