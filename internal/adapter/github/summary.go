// Package github formats GitHub Actions job summaries from local results.
package github

import (
	"io"
	"strings"
)

// DependencySummary treats repository-controlled text as an indented code block.
func DependencySummary(replay io.Reader, failed bool) (string, error) {
	const limit = 128 << 10 // Leave room for Markdown indentation on every line.
	data, err := io.ReadAll(io.LimitReader(replay, limit+1))
	if err != nil {
		return "", err
	}
	text := "\n### Dependency review · vee-diff\n\n"
	if len(data) == 0 {
		return text + "No report to display. Check the vee-diff log for errors.\n", nil
	}
	if failed {
		text += "**Comparison or replay needs attention.** Check the vee-diff log for diagnostics.\n\n"
	}
	if len(data) > limit {
		text += "Preview only. See the vee-diff log for the full report.\n\n"
		data = data[:limit]
	}
	body := strings.ToValidUTF8(string(data), "�")
	body = strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\r", "\n")
	return text + "    " + strings.ReplaceAll(strings.TrimSuffix(body, "\n"), "\n", "\n    ") + "\n", nil
}

// PnpmSummary accepts only the fixed public Markdown from the trial.
func PnpmSummary(public string, failed bool) string {
	const header = "\n### Experimental pnpm comparison for this PR\n\nThe separate `pnpm-research` job runs regression tests.\n\n"
	if failed || strings.TrimSpace(public) == "" {
		return header + "**Comparison failed.** Check the Git diff for changes to `package.json` and `pnpm-lock.yaml`.\n"
	}
	return header + strings.TrimSpace(public) + "\n"
}
