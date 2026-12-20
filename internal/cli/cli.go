// Package cli handles vee's command-line arguments, output, and exit status.
//
// See docs/specs/internal/cli/README.md for the package specification.
package cli

import (
	"context"
	"fmt"
	"io"
)

const rootUsage = diffUsage

func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "diff" {
		return runDiff(ctx, args[1:], stdout, stderr)
	}
	if helpRequested(args) {
		return writeHelp(stdout, rootUsage)
	}
	return writeUsage(stderr, rootUsage)
}

func helpRequested(args []string) bool {
	return len(args) == 1 && (args[0] == "-h" || args[0] == "--help")
}

func writeHelp(stdout io.Writer, usage string) int {
	if _, err := fmt.Fprintln(stdout, usage); err != nil {
		return 1
	}
	return 0
}

func writeUsage(stderr io.Writer, usage string) int {
	fmt.Fprintln(stderr, usage)
	return 2
}
