# ADR 0003. Store observations independently of coverage

Status — Proposed, 2026-12-07.

Separate observations, scope and coverage, and retain specific reasons and positive findings when collection fails in part. Compare under a shared dataset and comparable scope. Use Unknown when negative coverage or advisory identity cannot be established. Track planned vulnerability check completion independently of applicability, comparison status, and DB freshness. Incomplete planned checks outrank confirmed Introduced findings for exit status and both reasons remain in the report. This preserves the strengths of renodash PR #149 and addresses its review finding at the caller boundary. See [evidence](../specs/evidence.md).
