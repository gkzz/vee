package cli

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/gkzz/vee/internal/compare"
	"github.com/gkzz/vee/internal/custommanager"
	"github.com/gkzz/vee/internal/diff"
)

const configUsage = "Usage: vee config <command>\n\nCommands:\n  validate  Check .veerc.json in the current directory\n  show      Show effective local settings\n  preview   Preview custom manager matches in the working tree"
const configShowUsage = "Usage: vee config show\nList effective checks and custom managers from the local .veerc.json."
const previewUsage = "Usage: vee config preview\nList built-in checks and preview custom manager matches in tracked working tree files."
const validateUsage = "Usage: vee config validate\nCheck .veerc.json in the current directory without scanning repository files."

func runConfig(args []string, stdout, stderr io.Writer) int {
	if helpRequested(args) {
		return printHelp(stdout, configUsage)
	}
	if len(args) == 0 || (args[0] != "validate" && args[0] != "preview" && args[0] != "show") {
		return usageError(stderr, configUsage, "expected config validate, config show or config preview")
	}
	if args[0] != "preview" {
		usage := validateUsage
		if args[0] == "show" {
			usage = configShowUsage
		}
		if helpRequested(args[1:]) {
			return printHelp(stdout, usage)
		}
		if len(args) != 1 {
			return usageError(stderr, usage, "config "+args[0]+" takes no arguments")
		}
		settings, err := readLocalSettings()
		if err != nil {
			fmt.Fprintln(stderr, "Error: .veerc.json:", err)
			return 1
		}
		output := "Valid .veerc.json\n"
		if args[0] == "show" {
			output = settings.summary()
		}
		if _, err := io.WriteString(stdout, output); err != nil {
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

func (settings projectSettings) summary() string {
	options := settings.resolve(diff.Options{})
	var out strings.Builder
	fmt.Fprintln(&out, "Built-in checks:", strings.Join(compare.BuiltInChecks(options), ", "))
	for _, dir := range options.MiseLockDirs {
		fmt.Fprintf(&out, "mise.lock directory: %q\n", dir)
	}
	rules := slices.Clone(settings.customManagers)
	slices.SortFunc(rules, func(a, b custommanager.Rule) int { return strings.Compare(a.Name, b.Name) })
	for _, rule := range rules {
		fmt.Fprintf(&out, "Custom manager: %q (%s)\n", rule.Name, rule.CustomType)
	}
	if len(rules) == 0 {
		out.WriteString("No custom managers configured\n")
	}
	return out.String()
}
