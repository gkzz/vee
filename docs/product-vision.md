# Product vision

## Compare dependency declarations

vee shows how Go, npm and mise dependency declarations changed between local Git snapshots. Developers can inspect staged changes before committing or compare a pull request's commits in CI.

```sh
vee diff --staged
vee diff origin/main...HEAD
vee diff origin/main...HEAD --json
```

Comparison uses locally available Git history and needs no network access. CI callers provide the target commits and enough history to find their merge base.

The result describes `go.mod`, [`package.json`](specs/package-json.md) and [mise declarations](specs/mise.md). The optional [mise lock comparison](specs/mise-lock.md) also shows recorded versions. It does not resolve dependency graphs or assess vulnerability, compatibility or upgrade safety. Integrate other tools when those checks are needed. See [ADR 0011](adr/0011-package-json.md) for the scope decision.
