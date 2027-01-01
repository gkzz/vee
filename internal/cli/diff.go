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

const diffUsage = "Usage: vee diff --staged [--json]\n       vee diff --json --staged\n       vee diff A...B [--json]\n       vee diff --json A...B\n       Add --mise-task-tools to compare task tools and record enabled checks (JSON v5).\n       Add --mise-min-version before or after the target to compare the minimum required mise version.\n       Choose at most one lock option:\n         --mise-lock           .config/mise/config.toml + .config/mise/mise.lock (JSON v2)\n         --mise-lock-expanded  The fixed pair plus root mise.lock with mise.toml or .mise.toml (JSON v3)\n       Repeat --mise-lock-dir DIR with --mise-lock-expanded to add adjacent pairs (JSON v4).\n       Add --config to read .veerc.json from HEAD (--staged) or the merge base (A...B).\n       Use --config-path PATH instead to require a repository-relative settings file.\n       Add --github-actions for workflow steps or --dockerfile for base images (text only).\n       Explicit flags override settings. Enabled lockfile settings select expanded scope.\n       Add --dry-run to list planned checks without comparing files (text only).\n       Text is the default. Add --json for JSON (v1 by default)."

func runDiff(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return runDiffWithFormat(ctx, args, stdout, stderr, false)
}

// Keep the candidate JSON writer internal until the v6 cutover.
func runDiffWithFormat(ctx context.Context, args []string, stdout, stderr io.Writer, v6 bool) int {
	if helpRequested(args) {
		return printHelp(stdout, diffUsage)
	}
	invalid := func(reason string) int {
		return usageError(stderr, diffUsage, reason)
	}
	var target, settingsPath string
	var asJSON, dryRun bool
	var resolve staged.ResolveOptions
	var options diff.Options
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		switch arg {
		case "--github-actions", "--dockerfile":
			enabled := &options.GitHubActions
			if arg == "--dockerfile" {
				enabled = &options.Dockerfile
			}
			if *enabled {
				return invalid("duplicate " + arg + " option")
			}
			*enabled = true
		case "--config", "--config-path":
			if resolve != nil {
				return invalid("choose only one settings option")
			}
			if arg == "--config-path" {
				if len(args) == 0 || !staged.ValidSettingsPath(args[0]) {
					return invalid("--config-path requires a repository-relative file path")
				}
				settingsPath, args = args[0], args[1:]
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
		case "--dry-run":
			if dryRun {
				return invalid("duplicate --dry-run option")
			}
			dryRun = true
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
	if asJSON && dryRun {
		return invalid("--dry-run and --json are mutually exclusive")
	}
	if asJSON && !v6 && resolve != nil {
		// Reject unsupported scope before reading candidate files.
		resolve = func(opts diff.Options, raw string) (diff.Options, error) {
			resolved, err := resolveSettings(opts, raw)
			if err == nil && len(resolved.CustomManagers) > 0 {
				return diff.Options{}, report.ErrCustomJSON
			}
			return resolved, err
		}
	}
	var changes staged.Changes
	var err error
	source := "staged"
	if target == "--staged" {
		changes, err = staged.CaptureStaged(ctx, options, resolve, settingsPath)
	} else {
		a, b, ok := strings.Cut(target, "...")
		if !ok || !validEndpoint(a) || !validEndpoint(b) {
			return invalid("invalid revision range, expected A...B")
		}
		source = "committed"
		changes, err = staged.CaptureRevisions(ctx, a, b, options, resolve, settingsPath)
	}
	if err == nil && !dryRun {
		changes, err = changes.Compare()
	}
	if err != nil {
		fmt.Fprintf(stderr, "Cannot compare %s dependency declarations: %s\n", source, report.QuoteText(err.Error()))
		return 1
	}
	if dryRun {
		return writeDryRun(changes, stdout, stderr)
	}
	// Legacy JSON cannot record these checks, even when no changes match.
	references := changes.GitHubActions || changes.Dockerfile
	if references && asJSON && !v6 {
		fmt.Fprintln(stderr, "Workflow and Dockerfile checks require JSON v6. Run without --json for text output.")
		return 1
	}
	build := compare.Build
	if v6 || references {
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
	if code := writeDiff(changes, output, stdout, stderr); code != 0 {
		return code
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

func writeDiff(changes staged.Changes, output string, stdout, stderr io.Writer) int {
	if issue := changes.RevalidationIssue(); issue != "" {
		fmt.Fprintf(stderr, "Cannot verify Git snapshot (%s). Please retry.\n", report.QuoteText(issue))
		return 1
	}
	if _, err := io.WriteString(stdout, output); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// Keep the plan private until staged revalidation succeeds. The limit applies
// to rendered bytes, including quoting, independently of manifest read limits.
func writeDryRun(changes staged.Changes, stdout, stderr io.Writer) int {
	rows, err := changes.PlannedChecks()
	if err != nil {
		fmt.Fprintln(stderr, report.QuoteText(err.Error()))
		return 1
	}
	var plan, gaps strings.Builder
	const limit = 8 << 20
	appendLine := func(dst *strings.Builder, line string) bool {
		if len(line) > limit-plan.Len()-gaps.Len() {
			fmt.Fprintln(stderr, "dry-run output exceeds 8 MiB")
			return false
		}
		dst.WriteString(line)
		return true
	}
	for row := range rows {
		check := row.Check
		if row.Custom != "" {
			check = fmt.Sprintf("custom %q", row.Custom)
		}
		if !appendLine(&plan, fmt.Sprintf("%q: %s\n", row.Path, check)) {
			return 1
		}
	}
	for _, dir := range changes.MissingMiseDirs() {
		if !appendLine(&gaps, fmt.Sprintf("%q: miseLockDirectoryMissing: selected directory is absent from both snapshots\n", dir)) {
			return 1
		}
	}
	if plan.Len() == 0 && gaps.Len() == 0 {
		plan.WriteString("No checks planned\n")
	}
	if writeDiff(changes, plan.String(), stdout, stderr) != 0 {
		return 1
	}
	if gaps.Len() != 0 {
		io.WriteString(stderr, gaps.String())
		return 1
	}
	return 0
}
