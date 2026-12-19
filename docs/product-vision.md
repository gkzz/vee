# Product vision

## Compare dependency declarations

vee shows how Go and npm dependency declarations changed between local Git snapshots. Developers can inspect staged changes before committing or compare a pull request's commits in CI.

```sh
vee diff --staged
vee diff origin/main...HEAD
vee diff origin/main...HEAD --format json
```

Comparison uses locally available Git history and needs no network access. CI callers provide the target commits and enough history to find their merge base.

The result describes `go.mod` and [`package.json` declarations](specs/package-json.md). It does not resolve dependency graphs or assess vulnerability, compatibility or upgrade safety. Integrate other tools when those checks are needed. See [ADR 0011](adr/0011-package-json.md) for the scope decision.
