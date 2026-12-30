# Dependency review execution

[`actionrun`](../../../../internal/actionrun) runs a trusted vee executable against a local Git revision range. It has no dependency on GitHub, the research module or the product CLI implementation.

- Compare the supplied commits with the three-dot range, optional [settings path](../../project-settings.md) and selected mise flags. Save the JSON report in a temporary directory.
- Build the CLI for the running platform with a local toolchain and read-only modules. Ignore caller workspaces and build flags, including when the caller supplies only the runner.
- Replay every nonempty report, including an incomplete report after a failed comparison. Keep the comparison and replay exit codes separate.
- On Linux, report signal termination as 128 plus the signal number, matching Bash. Reserve `skipped` for commands that never started.
- Skip replay if there is no report. Fail the review if either command fails or the report is missing.
- Leave the full text available for logging. The caller removes its private temporary directory after it finishes reading the report.

The [GitHub adapter](../adapter/github/README.md) maps the result to action outputs. Caller setup, permissions and input selection are documented in the [GitHub Actions guide](../../../usage/github-actions.md#comparison-range).
