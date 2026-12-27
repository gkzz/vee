// Command summary is a CI-only adapter for GitHub job summaries.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/gkzz/vee/internal/adapter/github"
	"github.com/gkzz/vee/internal/report"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Could not write the GitHub review summary.")
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 5 && args[0] == "research" {
		return github.AppendFile(os.Getenv("GITHUB_STEP_SUMMARY"), github.ResearchSummary(args[1], args[2], args[3], args[4]))
	}
	if len(args) != 2 {
		return os.ErrInvalid
	}
	failed := args[1] != "0"
	var text string
	switch args[0] {
	case "diff":
		result, err := github.DependencySummary(os.Stdin, failed, savedReport(os.Getenv("VEE_REVIEW_REPORT")), os.Getenv("MISE_MIN_VERSION"))
		if err != nil {
			return err
		}
		text = result
	case "pnpm":
		public, err := io.ReadAll(os.Stdin)
		if err != nil {
			return err
		}
		text = github.PnpmSummary(string(public), failed)
	default:
		return os.ErrInvalid
	}
	return github.AppendFile(os.Getenv("GITHUB_STEP_SUMMARY"), text)
}

// Keep replay available even when an external CLI supplies an unfamiliar schema.
func savedReport(path string) *report.Report {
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
	r, err := report.ReadJSON(data)
	if err != nil {
		return nil
	}
	return &r
}
