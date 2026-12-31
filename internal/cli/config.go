package cli

import (
	"fmt"
	"io"
	"os"
)

const configUsage = "Usage: vee config <command>\n\nCommands:\n  validate  Check .veerc.json in the current directory\n  preview   Preview custom manager matches in the working tree"
const previewUsage = "Usage: vee config preview\nPreview custom manager matches in regular files in the current working tree."
const validateUsage = "Usage: vee config validate\nCheck .veerc.json in the current directory without scanning repository files."

func runConfig(args []string, stdout, stderr io.Writer) int {
	if helpRequested(args) {
		return printHelp(stdout, configUsage)
	}
	if len(args) == 0 || (args[0] != "validate" && args[0] != "preview") {
		return usageError(stderr, configUsage, "expected config validate or config preview")
	}
	if args[0] == "validate" {
		if helpRequested(args[1:]) {
			return printHelp(stdout, validateUsage)
		}
		if len(args) != 1 {
			return usageError(stderr, validateUsage, "config validate takes no arguments")
		}
		if _, err := readLocalSettings(); err != nil {
			fmt.Fprintln(stderr, "Error: .veerc.json:", err)
			return 1
		}
		if _, err := fmt.Fprintln(stdout, "Valid .veerc.json"); err != nil {
			return 1
		}
		return 0
	}
	if helpRequested(args[1:]) {
		return printHelp(stdout, previewUsage)
	}
	if len(args) != 1 {
		return usageError(stderr, previewUsage, "config preview takes no arguments")
	}
	if err := previewLocalSettings(stdout); err != nil {
		fmt.Fprintln(stderr, "Error: config preview:", err)
		return 1
	}
	return 0
}

func validateLocalSettings() error { _, err := readLocalSettings(); return err }

func readLocalSettings() (projectSettings, error) {
	const path = ".veerc.json"
	const limit = 1 << 20
	info, err := os.Lstat(path)
	if err != nil {
		return projectSettings{}, err
	}
	if !info.Mode().IsRegular() {
		return projectSettings{}, fmt.Errorf("expected a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return projectSettings{}, err
	}
	defer file.Close()
	current, err := file.Stat()
	if err != nil {
		return projectSettings{}, err
	}
	if !os.SameFile(info, current) {
		return projectSettings{}, fmt.Errorf("settings file changed while opening")
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return projectSettings{}, err
	}
	if len(raw) > limit {
		return projectSettings{}, fmt.Errorf("settings exceed 1 MiB")
	}
	return parseSettings(string(raw))
}
