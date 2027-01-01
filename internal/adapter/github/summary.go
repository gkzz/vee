// Package github formats GitHub Actions job summaries from local results.
package github

import (
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/gkzz/vee/internal/report"
)

// PreviewLimit leaves room for indentation on every line of the summary.
const PreviewLimit = 128 << 10

// MinimumVersionHint supplies a fallback for reports without recorded scope.
// A false Action input leaves the choice to project settings.
func MinimumVersionHint(input, configPath string) string {
	if configPath != "" && input == "false" {
		return ""
	}
	return input
}

// DependencySummary treats repository-controlled text as an indented code block.
func DependencySummary(replay io.Reader, failed bool, saved *report.Report, minimum string) (string, error) {
	data, err := io.ReadAll(io.LimitReader(replay, PreviewLimit+1))
	if err != nil {
		return "", err
	}
	text := "\n### Dependency review · vee-diff\n\n"
	if len(data) == 0 {
		return text + "No report to display. Check the vee-diff log for errors.\n", nil
	}
	if note := reviewNote(saved, failed, minimum); note != "" {
		text += note + "\n\n"
	}
	if len(data) > PreviewLimit {
		text += "Preview only. See the vee-diff log for the full report.\n\n"
		data = data[:PreviewLimit]
	}
	body := strings.ToValidUTF8(string(data), "�")
	body = strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\r", "\n")
	if saved != nil {
		body = addCustomWarnings(body, saved)
	}
	return text + "    " + strings.ReplaceAll(strings.TrimSuffix(body, "\n"), "\n", "\n    ") + "\n", nil
}

// addCustomWarnings keeps match-loss diagnostics beside the affected custom
// result. It accepts only the fixed reasons emitted by the custom scanner so
// arbitrary diagnostic text cannot introduce Markdown or expose source data.
func addCustomWarnings(body string, saved *report.Report) string {
	type warning struct {
		path, name, reason string
	}
	var warnings []warning
	for _, diagnostic := range saved.Diagnostics {
		if diagnostic.Code != "customManagerIncomplete" {
			continue
		}
		if saved.Custom == nil {
			continue
		}
		for _, change := range saved.Custom.Changes {
			reason, ok := strings.CutPrefix(diagnostic.Message, "custom manager "+strconv.Quote(change.Name)+": ")
			if !ok || diagnostic.PackageFile != change.Path {
				continue
			}
			switch reason {
			case "possible match loss", "match limit exceeded", "empty or unmatched version capture",
				"cannot confirm file absence", "not a regular file", "input limit exceeded":
				warnings = append(warnings, warning{change.Path, change.Name, reason})
			}
			break
		}
	}
	for _, item := range warnings {
		identity := "  custom manager " + strconv.Quote(item.name) + " (regex)"
		lines := strings.Split(body, "\n")
		currentPath := ""
		for i, line := range lines {
			if line != "" && !strings.HasPrefix(line, " ") {
				currentPath = line
			}
			if line != identity {
				continue
			}
			heading := strings.TrimSpace(report.QuoteText(item.path))
			if strings.TrimSpace(currentPath) != heading {
				continue
			}
			at := i
			for at+1 < len(lines) && !strings.HasPrefix(lines[at+1], "  custom manager ") &&
				(strings.HasPrefix(lines[at+1], "    before: ") || strings.HasPrefix(lines[at+1], "    after: ")) {
				at++
			}
			lines = append(lines[:at+1], append([]string{"    WARNING: custom manager " + strconv.Quote(item.name) + " is incomplete: " + item.reason}, lines[at+1:]...)...)
			body = strings.Join(lines, "\n")
			break
		}
	}
	return body
}

func reviewNote(saved *report.Report, failed bool, minimum string) string {
	if saved == nil {
		return "**Unverified replay.** The saved report is missing or invalid. Check the vee-diff log for diagnostics."
	}
	if note := emptyReviewNote(saved, failed, minimum); note != "" {
		return note
	}
	if failed || !saved.Complete {
		return "**Comparison or replay needs attention.** Check the vee-diff log for diagnostics."
	}
	return ""
}

// ReviewLog formats only fixed guidance. The guarded replay already includes
// repository values, selected directories and totals.
func ReviewLog(saved *report.Report, failed bool, minimum string) string {
	if saved == nil {
		return "Review context unavailable. Check the command flags and diagnostics."
	}
	note := reviewNote(saved, failed, minimum)
	return strings.NewReplacer("**", "", "`", "").Replace(note)
}

// Custom results and grouped lock updates can be the only confirmed findings.
func emptyReviewNote(r *report.Report, failed bool, minimum string) string {
	if r == nil || len(r.Changes) > 0 || (r.Custom != nil && len(r.Custom.Changes) > 0) {
		return ""
	}
	unavailable := false
	if r.MiseLock != nil {
		if len(r.MiseLock.Updates) > 0 {
			return ""
		}
		unavailable = r.MiseLock.Status == "unavailable"
	}
	for _, pair := range r.MisePairs {
		if len(pair.Updates) > 0 {
			return ""
		}
		unavailable = unavailable || pair.Status == "unavailable"
	}
	if !r.Complete {
		return "**Comparison incomplete. No changes confirmed.** Check the vee-diff log for diagnostics before drawing conclusions."
	}
	if failed {
		return ""
	}
	if r.Replay != nil {
		return v6EmptyReviewNote(r, unavailable)
	}
	text := "**No changes detected in the enabled checks.**\n\n" +
		"- Go requirements, npm `dependencies` and `devDependencies`, and mise tool requests are in scope.\n"
	if r.Scope != nil {
		minimum = strconv.FormatBool(r.Scope.MiseMinVersion)
		text += "- mise task tool checks are enabled.\n"
	}
	switch minimum {
	case "true":
		text += "- mise minimum version checks are enabled.\n"
	case "false":
		text += "- mise minimum version checks are disabled.\n"
	}
	switch {
	case r.MiseLock == nil && r.MisePairs == nil:
		text += "- This comparison excludes mise lockfiles."
	case r.MiseLock != nil:
		text += "- Only `.config/mise/mise.lock` is in scope for lockfile checks."
	case len(r.MiseLockDirs) == 0:
		text += "- The root `mise.lock` and `.config/mise/mise.lock` are in scope. Nested lockfiles elsewhere are excluded."
	default:
		text += "- Lockfile checks cover the fixed pair, the root pair and the selected directories listed in the report."
	}
	if unavailable {
		text += " Lock data was unavailable for at least one pair."
	}
	return text + "\n\nExpected an update? Check the changed files and comparison flags in the vee-diff log."
}

// PnpmSummary accepts only the fixed public Markdown from the trial.
func PnpmSummary(public string, failed bool) string {
	const header = "\n### Experimental pnpm comparison for this PR\n\nThe separate `vee-pnpm-research` job runs regression tests.\n\n"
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

// AppendDependencySummary shares the saved report and replay policy with the standalone writer.
func AppendDependencySummary(target string, replay io.Reader, failed bool, saved *report.Report, minimum string) error {
	text, err := DependencySummary(replay, failed, saved, minimum)
	if err != nil {
		return err
	}
	return AppendFile(target, text)
}

// ReadSavedReport returns nil when the report is unavailable or unsupported.
// Callers can still display the original replay with an unverified notice.
func ReadSavedReport(path string) *report.Report {
	return readSavedReport(path, report.ReadJSON)
}

func readSavedReport(path string, read func([]byte) (report.Report, error)) *report.Report {
	if path == "" {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	const limit = 32 << 20
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(data) > limit {
		return nil
	}
	r, err := read(data)
	if err != nil {
		return nil
	}
	return &r
}

func v6EmptyReviewNote(r *report.Report, unavailable bool) string {
	labels := map[string]string{
		"gomod.requirements":    "Go requirements",
		"npm.dependencies":      "npm `dependencies` and `devDependencies`",
		"mise.tools":            "mise tool requests",
		"mise.minimum":          "mise minimum version",
		"mise.task-tools":       "mise task tools",
		"mise.lockfile":         "mise lockfiles",
		"github-actions.step":   "GitHub Actions steps",
		"dockerfile.base-image": "Dockerfile base images",
	}
	checks := make([]string, 0, len(r.Replay.Enabled))
	for _, check := range r.Replay.Enabled {
		if label, ok := labels[check]; ok {
			checks = append(checks, label)
		}
	}
	text := "**No changes detected in the enabled checks.**\n\n- Enabled checks: " + strings.Join(checks, ", ") + ".\n"
	if slices.Contains(r.Replay.Enabled, "mise.task-tools") {
		text += "- mise task tool checks are enabled.\n"
	}
	if slices.Contains(r.Replay.Enabled, "mise.minimum") {
		text += "- mise minimum version checks are enabled.\n"
	} else {
		text += "- mise minimum version checks are disabled.\n"
	}
	switch {
	case !slices.Contains(r.Replay.Enabled, "mise.lockfile"):
		text += "- This comparison excludes mise lockfiles."
	case r.Replay.LockMode == "fixed":
		text += "- Only `.config/mise/mise.lock` is in scope for lockfile checks."
	case len(r.MiseLockDirs) == 0:
		text += "- The root `mise.lock` and `.config/mise/mise.lock` are in scope. Nested lockfiles elsewhere are excluded."
	default:
		text += "- Lockfile checks cover the fixed pair, the root pair and selected directories listed in the report."
	}
	if unavailable {
		text += " Lock data was unavailable for at least one pair."
	}
	return text + "\n\nExpected an update? Check the changed files and comparison flags in the vee-diff log."
}
