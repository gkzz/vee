package cli

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"

	"github.com/gkzz/vee/internal/compare"
	"github.com/gkzz/vee/internal/diff"
	"github.com/gkzz/vee/internal/report"
	"github.com/gkzz/vee/internal/staged"
)

const diffUsage = "Usage: vee diff --staged [--json]\n       vee diff --json --staged\n       vee diff A...B [--json]\n       vee diff --json A...B\n       Add --mise-task-tools to compare task tools and record enabled checks (JSON v5).\n       Add --mise-min-version before or after the target to compare the minimum required mise version.\n       Choose at most one lock option:\n         --mise-lock           .config/mise/config.toml + .config/mise/mise.lock (JSON v2)\n         --mise-lock-expanded  The fixed pair plus root mise.lock with mise.toml or .mise.toml (JSON v3)\n       Repeat --mise-lock-dir DIR with --mise-lock-expanded to add adjacent pairs (JSON v4).\n       Add --config to read .veerc.json from HEAD (--staged) or the merge base (A...B).\n       Explicit flags override settings. Enabled lockfile settings select expanded scope.\n       Text is the default. Add --json for JSON (v1 by default)."

func runDiff(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return runDiffWithFormat(ctx, args, stdout, stderr, false)
}

// Keep the candidate checks and writer off the public path until the v6 cutover.
func runDiffWithFormat(ctx context.Context, args []string, stdout, stderr io.Writer, v6 bool) int {
	if helpRequested(args) {
		return printHelp(stdout, diffUsage)
	}
	invalid := func(reason string) int {
		return usageError(stderr, diffUsage, reason)
	}
	var target string
	var asJSON bool
	var resolve staged.ResolveOptions
	var options diff.Options
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		switch arg {
		case "--github-actions", "--dockerfile":
			if !v6 {
				return invalid("invalid diff option")
			}
			enabled := &options.GitHubActions
			if arg == "--dockerfile" {
				enabled = &options.Dockerfile
			}
			if *enabled {
				return invalid("duplicate " + arg + " option")
			}
			*enabled = true
		case "--config":
			if resolve != nil {
				return invalid("duplicate --config option")
			}
			resolve = resolveSettings
		case "--mise-lock":
			if options.MiseLock {
				return invalid("duplicate --mise-lock option")
			}
			options.MiseLock = true
		case "--mise-lock-expanded":
			if options.MiseLockExpanded {
				return invalid("duplicate --mise-lock-expanded option")
			}
			options.MiseLockExpanded = true
		case "--mise-lock-dir":
			if len(args) == 0 {
				return invalid("--mise-lock-dir requires a directory")
			}
			dir := strings.TrimSuffix(args[0], "/")
			if !report.ValidMiseLockDir(dir) {
				return invalid("expected a repository-relative mise subdirectory")
			}
			options.MiseLockDirs = append(options.MiseLockDirs, dir)
			args = args[1:]
		case "--mise-task-tools":
			if options.MiseTaskTools {
				return invalid("duplicate --mise-task-tools option")
			}
			options.MiseTaskTools = true
		case "--mise-min-version":
			if options.MiseMinVersion {
				return invalid("duplicate --mise-min-version option")
			}
			options.MiseMinVersion = true
		case "--json":
			if asJSON {
				return invalid("duplicate --json option")
			}
			asJSON = true
		case "-h", "--help":
			return invalid("help must be used alone")
		default:
			if strings.HasPrefix(arg, "-") && arg != "--staged" {
				return invalid("invalid diff option")
			}
			if target != "" || arg == "" {
				return invalid("expected exactly one of --staged or A...B")
			}
			target = arg
		}
	}
	if len(options.MiseLockDirs) > 0 {
		if !options.MiseLockExpanded {
			return invalid("--mise-lock-dir requires --mise-lock-expanded")
		}
		slices.Sort(options.MiseLockDirs)
		options.MiseLockDirs = slices.Compact(options.MiseLockDirs)
	}
	if options.MiseLock && options.MiseLockExpanded {
		return invalid("--mise-lock and --mise-lock-expanded are mutually exclusive")
	}
	if target == "" {
		return invalid("expected --staged or A...B")
	}
	var changes staged.Changes
	var err error
	source := "staged"
	if target == "--staged" {
		changes, err = staged.ReadChanges(ctx, options, resolve)
	} else {
		a, b, ok := strings.Cut(target, "...")
		if !ok || !validEndpoint(a) || !validEndpoint(b) {
			return invalid("invalid revision range, expected A...B")
		}
		source = "committed"
		changes, err = staged.ReadRevisionChanges(ctx, a, b, options, resolve)
	}
	if err != nil {
		fmt.Fprintf(stderr, "Cannot compare %s dependency declarations: %s\n", source, report.QuoteText(err.Error()))
		return 1
	}
	build := compare.Build
	if v6 {
		build = compare.BuildV6
	}
	result := build(changes.Result)
	if err := result.ValidateEncoding(); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	var output string
	if asJSON {
		if v6 {
			output, err = result.JSONV6()
		} else {
			output, err = result.JSON()
		}
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	} else {
		output = result.Text()
	}
	if issue := changes.RevalidationIssue(); issue != "" {
		fmt.Fprintf(stderr, "Cannot verify Git snapshot (%s). Please retry.\n", report.QuoteText(issue))
		return 1
	}
	if _, err := io.WriteString(stdout, output); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if !result.Complete {
		if asJSON {
			return 1
		}
		for _, issue := range result.Diagnostics {
			fmt.Fprintf(stderr, "%s: %s\n", report.QuoteText(issue.PackageFile), issue.Message)
		}
		return 1
	}
	return 0
}

func validEndpoint(name string) bool {
	if name == "" || name == "@" || strings.HasPrefix(name, "-") || strings.ContainsAny(name, " ~^:?*[\\") || strings.Contains(name, "..") || strings.Contains(name, "@{") || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return !strings.HasSuffix(name, ".")
}
