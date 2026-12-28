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
		path, minimum := os.Getenv("VEE_REVIEW_REPORT"), os.Getenv("MISE_MIN_VERSION")
		if err := github.AppendDependencySummary(os.Getenv("GITHUB_STEP_SUMMARY"), os.Stdin, failed, path, minimum); err != nil {
			return err
		}
		if dest := os.Getenv("VEE_REVIEW_LOG"); dest != "" {
			return os.WriteFile(dest, []byte(github.ReviewLog(path, failed, minimum)), 0600)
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
