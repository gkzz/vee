// Package cli handles vee's command-line arguments, output, and exit status.
//
// See docs/specs/internal/cli/README.md for the package specification.
package cli

import (
	"context"
	"fmt"
	"io"
)

const rootUsage = "Usage: vee <command> [arguments]\n\nCommands:\n  diff  Compare dependency declarations"

func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "diff" {
		return runDiff(ctx, args[1:], stdout, stderr)
	}
	if helpRequested(args) {
		if err := writeUsage(stdout, rootUsage); err != nil {
			return 1
		}
		return 0
	}
	reason := "unknown command"
	if len(args) == 0 {
		reason = "missing command"
	} else if helpRequested(args[:1]) {
		reason = "help must be used alone"
	}
	if err := writeUsageError(stderr, rootUsage, reason); err != nil {
		return 1
	}
	return 2
}

func helpRequested(args []string) bool {
	return len(args) == 1 && (args[0] == "-h" || args[0] == "--help")
}

func writeUsage(w io.Writer, usage string) error {
	_, err := fmt.Fprintln(w, usage)
	return err
}

func writeUsageError(stderr io.Writer, usage, reason string) error {
	return writeUsage(stderr, "Error: "+reason+"\n"+usage)
}
