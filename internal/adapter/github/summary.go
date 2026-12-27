// Package github formats GitHub Actions job summaries from local results.
package github

import (
	"io"
	"os"
	"strings"
)

// PreviewLimit leaves room for indentation on every line of the summary.
const PreviewLimit = 128 << 10

// DependencySummary treats repository-controlled text as an indented code block.
func DependencySummary(replay io.Reader, failed bool) (string, error) {
	data, err := io.ReadAll(io.LimitReader(replay, PreviewLimit+1))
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
	if len(data) > PreviewLimit {
		text += "Preview only. See the vee-diff log for the full report.\n\n"
		data = data[:PreviewLimit]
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

// AppendFile appends text to a GitHub Actions environment file.
func AppendFile(path, text string) error {
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	_, err = io.WriteString(out, text)
	if closeErr := out.Close(); err == nil {
		return closeErr
	}
	return err
}
