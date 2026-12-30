package cli

import (
	"fmt"
	"io"
	"os"
)

const configUsage = "Usage: vee config <command>\n\nCommands:\n  validate  Check .veerc.json in the current directory"
const validateUsage = "Usage: vee config validate\nCheck .veerc.json in the current directory without scanning repository files."

func runConfig(args []string, stdout, stderr io.Writer) int {
	if helpRequested(args) {
		return printHelp(stdout, configUsage)
	}
	if len(args) == 0 || args[0] != "validate" {
		return usageError(stderr, configUsage, "expected config validate")
	}
	if helpRequested(args[1:]) {
		return printHelp(stdout, validateUsage)
	}
	if len(args) != 1 {
		return usageError(stderr, validateUsage, "config validate takes no arguments")
	}
	if err := validateLocalSettings(); err != nil {
		fmt.Fprintln(stderr, "Error: .veerc.json:", err)
		return 1
	}
	if _, err := fmt.Fprintln(stdout, "Valid .veerc.json"); err != nil {
		return 1
	}
	return 0
}

func validateLocalSettings() error {
	const path = ".veerc.json"
	const limit = 1 << 20
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("expected a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	current, err := file.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(info, current) {
		return fmt.Errorf("settings file changed while opening")
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return err
	}
	if len(raw) > limit {
		return fmt.Errorf("settings exceed 1 MiB")
	}
	_, err = parseSettings(string(raw))
	return err
}
