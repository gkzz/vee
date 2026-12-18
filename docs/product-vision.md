# Product vision

## Compare dependency declarations

vee shows how Go dependency declarations changed between local Git snapshots. Developers can inspect staged changes before committing or compare a pull request's commits in CI.

```sh
vee diff --staged
vee diff origin/main...HEAD
vee diff origin/main...HEAD --format json
```

Comparison uses locally available Git history and needs no network access. CI callers provide the target commits and enough history to find their merge base.

The result describes `go.mod` declarations. It does not resolve dependency graphs or assess vulnerability, compatibility or upgrade safety. Integrate other tools when those checks are needed. See [ADR 0010](https://github.com/gkzz/vee/discussions/107) for the proposed scope.
