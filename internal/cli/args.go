package cli

import (
	"fmt"
	"io"
)

func helpRequested(args []string) bool {
	return len(args) == 1 && (args[0] == "-h" || args[0] == "--help")
}

// Commands choose the diagnostic. These helpers return the CLI exit status.
func printHelp(stdout io.Writer, usage string) int {
	if _, err := fmt.Fprintln(stdout, usage); err != nil {
		return 1
	}
	return 0
}

func usageError(stderr io.Writer, usage, reason string) int {
	if _, err := fmt.Fprintln(stderr, "Error: "+reason+"\n"+usage); err != nil {
		return 1
	}
	return 2
}
