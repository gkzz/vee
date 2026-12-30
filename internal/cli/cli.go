// Package cli handles vee's command-line arguments, output, and exit status.
//
// See docs/specs/internal/cli/README.md for the package specification.
package cli

import (
	"context"
	"io"
	"os"
)

const rootUsage = "Usage: vee <command> [arguments]\n\nCommands:\n  config  Check project settings\n  diff    Compare dependency declarations\n  show    Display a saved JSON v1, v2, v3, v4 or v5 report"

func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "config":
			return runConfig(args[1:], stdout, stderr)
		case "diff":
			return runDiff(ctx, args[1:], stdout, stderr)
		case "show":
			return runShow(args[1:], os.Stdin, stdout, stderr)
		}
	}
	if helpRequested(args) {
		return printHelp(stdout, rootUsage)
	}
	reason := "unknown command"
	if len(args) == 0 {
		reason = "missing command"
	} else if helpRequested(args[:1]) {
		reason = "help must be used alone"
	}
	return usageError(stderr, rootUsage, reason)
}
