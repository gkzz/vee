# Threat model

vee reads Git metadata and manifest contents from local snapshots and prints a comparison. Git repository data is untrusted input.

| Boundary | Risk and control |
| --- | --- |
| Git process | Repository configuration or partial clones could trigger helpers or fetches. Disable lazy fetching and unsafe inherited behavior for reads. |
| Git objects and paths | Malformed manifests, unusual paths, symlinks and gitlinks can obscure correspondence. Read captured object IDs, validate paths and report ambiguity instead of inventing additions or removals. |
| npm input | Reject malformed JSON, duplicate keys and invalid Unicode before comparing [package.json](specs/package-json.md) declarations. |
| Snapshot to output | The index may change during comparison. Revalidate the relevant snapshot before printing and report failure if it changed. |
| Output | Manifest names can contain terminal control characters. Escape terminal values and encode JSON structurally. |

Comparison performs no network requests and does not change the worktree or Git index. It does not assess vulnerability, compatibility or upgrade safety. See the [Git snapshot contract](specs/git-snapshot.md).
