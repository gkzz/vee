# Get started with vee

## Install

From the root of this repository, run the following command with Go 1.26 or later. Add your Go binary directory to `PATH`.

```sh
go install ./cmd/vee
```

## Run your first comparison

1. Open a Git repository with at least one commit.
2. Run `vee diff HEAD...HEAD` to compare the same commit twice. Expect `No dependency changes.` and exit code 0.
3. Run `vee diff --staged` to review the index. Unstaged edits stay outside this comparison.
4. Check the [example output](../../README.md#quickstart) or [investigate an unexpected result](troubleshooting.md).

For a pull request, fetch both revisions and their history. Choose a [revision range](commands.md#compare-dependencies) or [set up GitHub Actions](github-actions.md).
