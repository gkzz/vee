# vee

See what changed in your dependencies.

vee compares Go dependency declarations across local Git snapshots. Use it before committing changes or reviewing a pull request. Comparison requires no network access.

## Use

From this repository, run `go install ./cmd/vee` with Go 1.26 or later. Put your Go binary directory on `PATH`.

```sh
# Compare HEAD with the Git index
vee diff --staged

# Compare the merge base with the pull request head
vee diff origin/main...HEAD

# Read the same changes as JSON
vee diff origin/main...HEAD --format json
```

The [staged comparison](docs/specs/staged-diff.md) ignores unstaged edits. In CI, check out the target commit and provide both refs and enough history to establish a unique merge base. The [revision comparison](docs/specs/revision-diff.md) never fetches missing objects.

vee compares direct and indirect requirements in `go.mod`. It does not resolve a build graph or assess upgrade safety.

| Exit | Meaning |
| --- | --- |
| 0 | Complete comparison, including downgrades |
| 1 | Failed or incomplete comparison |
| 2 | Invalid arguments |

With [JSON version 1](docs/specs/staged-diff.md#json-output), check `complete` and `diagnostics` before using `changes`. An incomplete report keeps confirmed changes. A failure can leave stdout empty.

## Migration

This breaking change removes `review`, `sync` and `evidence`. Use `vee diff --staged` for local inspection. Replace any security gate with a separate scanner and policy check. The [previous implementation](https://github.com/gkzz/vee/tree/archive/review-engine-v1) remains available for reference.

See the [documentation](docs/README.md) and [contributing guide](CONTRIBUTING.md).
