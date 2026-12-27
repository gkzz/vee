// Command summary is a CI-only adapter for the two review actions.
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
	if len(args) != 2 {
		return os.ErrInvalid
	}
	failed := args[1] != "0"
	var text string
	switch args[0] {
	case "diff":
		result, err := github.DependencySummary(os.Stdin, failed)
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
	out, err := os.OpenFile(os.Getenv("GITHUB_STEP_SUMMARY"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	_, err = io.WriteString(out, text)
	if closeErr := out.Close(); err == nil {
		return closeErr
	}
	return err
}
