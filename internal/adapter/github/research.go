package github

import "strings"

// ResearchSummary renders only fixed labels. Step outcomes never include test logs.
func ResearchSummary(graph, policy, summary, action string) string {
	var rows strings.Builder
	passed, skipped, failed := 0, 0, false
	for _, check := range []struct{ name, outcome string }{
		{"Graph traversal", graph},
		{"Renovate policy", policy},
		{"Public summary", summary},
		{"Action integration", action},
	} {
		label := "Unknown"
		switch check.outcome {
		case "success":
			label = "Passed"
			passed++
		case "failure":
			label = "Failed"
			failed = true
		case "skipped":
			label = "Not run"
			skipped++
		case "cancelled":
			label = "Cancelled"
		}
		rows.WriteString("| " + check.name + " | " + label + " |\n")
	}
	message := "Regression checks incomplete. Inspect the vee-pnpm-research log."
	switch {
	case passed == 4:
		message = "All four offline checks passed."
	case failed:
		message = "Regression checks failed. Open the failed step in the vee-pnpm-research log."
	case skipped == 4:
		message = "No regression checks ran. Check the setup steps in the vee-pnpm-research log."
	}
	return "\n### pnpm research · Regression tests\n\n" + message +
		"\n\n| Check | Result |\n| --- | --- |\n" + rows.String() +
		"\nThese checks use test fixtures. On eligible Renovate PRs, see `vee-pnpm-experimental` for dependency changes.\n"
}
