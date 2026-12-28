# Two YAML documents in a root pnpm lockfile

For [#255](https://github.com/gkzz/vee/issues/255), keep rejecting streams with two or more
documents in the research comparison. Reading either document alone can hide
a change. The current walker follows project dependency groups and cannot
account for the boot graph.

## Observed input

The [corp replay](../traversal/README.md#replay-inputs) uses the same root
lockfile blob at both endpoints. At `e7f6736`, both documents declare
`lockfileVersion: '9.0'` and importer `.`. The first contains
`configDependencies` and `packageManagerDependencies`. The second contains
`devDependencies`. This observation covers only the root file.
[Multiple package roots](https://github.com/gkzz/vee/issues/254) are a separate question.

[pnpm describes the document order](https://pnpm.io/lockfile) as an optional
boot document followed by the project document. Each has its own
[package and snapshot maps](https://pnpm.io/lockfile-format).
The version and importer alone cannot identify the role. Combining the maps
could resolve an edge against a snapshot from the wrong graph.

## Offline reproduction

The [synthetic fixture](pnpm-lock.yaml) keeps one dependency per document.
It needs no repository history. After the [research setup](../../README.md#run-from-the-vee-root),
run these checks from the vee root.

```sh
make -s -C research/pnpm test summary-test
```

The [public tests](../../summary/documents_test.go) compare isolated documents
as controls. The [private tests](../../fixtures.mjs) check the diagnostic,
raw file change flag and rendered stages.

| Input | What an incomplete read misses | Full stream |
| --- | --- | --- |
| Identical two-document files | Equal bytes do not establish graph coverage | Unsupported |
| Only the boot resolution changes | The project alone looks unchanged | Unsupported |
| Only the project resolution changes | The boot document alone looks unchanged. The project alone shows one direct change. | Unsupported |
| Reversed documents or two project documents | Position alone cannot establish valid roles | Unsupported |
| Empty, malformed or additional documents | A valid first document cannot establish a valid stream | Unsupported |

The [shared parser](../../summary/internal/graph/graph.go) requires the second decode to reach
the end of the stream. A decoded second document triggers the extra document
diagnostic. A syntax error during that decode triggers the invalid YAML
diagnostic. The parser stops at the second document and makes no claim about
later content. The root-only replay reports unsupported input with counts on or off. The [selected-root summary](../../../../docs/specs/pnpm-roots.md) records a graph coverage gap for this pair.

Supporting both graphs would require a decision on role validation,
boot dependency coverage and how to report changes across graphs.
Keep that decision in a separate Discussion before changing behavior.
