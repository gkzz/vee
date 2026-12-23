# Product vision

## Compare dependency declarations

vee shows how Go, npm and mise dependency declarations changed between local Git snapshots. Developers can inspect staged changes before committing or compare a pull request's commits in CI.

```sh
vee diff --staged
vee diff origin/main...HEAD
vee diff origin/main...HEAD --json
```

Comparison uses locally available Git history and needs no network access. CI callers provide the target commits and enough history to find their merge base.

The result describes [Go requirements](specs/staged-diff.md), [npm declarations](specs/package-json.md) and [mise tool declarations](specs/mise.md). The optional [mise lock comparison](specs/mise-lock.md) also shows recorded versions. vee does not resolve dependency graphs or assess vulnerability, compatibility or upgrade safety. Integrate other tools when those checks are needed. See [ADR 0010](adr/0010-deterministic-dependency-diffs.md) for the product scope, [ADR 0011](adr/0011-package-json.md) for npm declarations and [ADR 0013](adr/0013-mise.md) for mise tools.
