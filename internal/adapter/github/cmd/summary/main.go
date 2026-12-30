// Command summary is a CI-only adapter for GitHub job summaries.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/gkzz/vee/internal/adapter/github"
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
		saved := github.ReadSavedReport(os.Getenv("VEE_REVIEW_REPORT"))
		minimum := github.MinimumVersionHint(os.Getenv("MISE_MIN_VERSION"), os.Getenv("CONFIG_PATH"))
		if err := github.AppendDependencySummary(os.Getenv("GITHUB_STEP_SUMMARY"), os.Stdin, failed, saved, minimum); err != nil {
			return err
		}
		if dest := os.Getenv("VEE_REVIEW_LOG"); dest != "" {
			out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			_, err = out.WriteString(github.ReviewLog(saved, failed, minimum))
			if closeErr := out.Close(); err == nil {
				return closeErr
			}
			return err
		}
		return nil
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
