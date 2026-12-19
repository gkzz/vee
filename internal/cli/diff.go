package cli

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/gkzz/vee/internal/diff"
	"github.com/gkzz/vee/internal/staged"
	"golang.org/x/mod/semver"
)

const diffUsage = "Usage: vee diff --staged [--json]\n       vee diff A...B [--json]"

func runDiff(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		if _, err := fmt.Fprintln(stdout, diffUsage); err != nil {
			return 1
		}
		return 0
	}
	asJSON := len(args) == 2 && args[1] == "--json"
	if asJSON {
		args = args[:1]
	}
	if len(args) != 1 {
		fmt.Fprintln(stderr, diffUsage)
		return 2
	}
	var changes staged.Changes
	var err error
	source := "staged"
	if args[0] == "--staged" {
		changes, err = staged.ReadChanges(ctx)
	} else {
		a, b, ok := strings.Cut(args[0], "...")
		if !ok || !validEndpoint(a) || !validEndpoint(b) {
			fmt.Fprintln(stderr, diffUsage)
			return 2
		}
		source = "committed"
		changes, err = staged.ReadRevisionChanges(ctx, a, b)
	}
	if err != nil {
		fmt.Fprintf(stderr, "Cannot compare %s dependency declarations: %s\n", source, diffText(err.Error()))
		return 1
	}
	report := newDiffReport(changes)
	if err := report.validateEncoding(); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	var output string
	if asJSON {
		output, err = formatDiffJSON(report)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	} else {
		output = formatDiff(report)
	}
	if issue := changes.RevalidationIssue(); issue != "" {
		fmt.Fprintf(stderr, "Cannot verify Git snapshot (%s). Please retry.\n", diffText(issue))
		return 1
	}
	if _, err := io.WriteString(stdout, output); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if !report.Complete {
		if asJSON {
			return 1
		}
		for _, issue := range report.Diagnostics {
			fmt.Fprintf(stderr, "%s: %s\n", diffText(issue.PackageFile), issue.Message)
		}
		return 1
	}
	return 0
}

// Git paths and manifest values can contain terminal control characters.
func diffText(value string) string {
	if strings.IndexFunc(value, func(r rune) bool { return !unicode.IsPrint(r) || r == unicode.ReplacementChar }) >= 0 {
		return strconv.Quote(value)
	}
	return value
}

func formatDiff(report diffReport) string {
	var out strings.Builder
	incomplete := !report.Complete
	if incomplete {
		out.WriteString("Comparison incomplete\n")
	}
	rows := report.Changes
	path := ""
	for _, row := range rows {
		if path != row.PackageFile {
			if out.Len() > 0 {
				out.WriteByte('\n')
			}
			path = row.PackageFile
			fmt.Fprintln(&out, diffText(path))
		}
		marker, versions := diffVersions(row)
		name := diffText(row.DepName)
		if typ := row.displayType(); typ != "require" {
			name = typ + ":" + name
		}
		if row.Before != nil && row.After != nil && row.Before.DepType != row.After.DepType {
			versions += fmt.Sprintf(" (type: %s to %s)", row.Before.DepType, row.After.DepType)
		}
		fmt.Fprintf(&out, "  %s %s  %s\n", marker, name, versions)
	}
	if incomplete {
		return out.String()
	}
	switch len(rows) {
	case 0:
		return "No dependency changes.\n"
	case 1:
		out.WriteString("\n1 changed requirement\n")
	default:
		fmt.Fprintf(&out, "\n%d changed requirements\n", len(rows))
	}
	return out.String()
}

type changeType string

const (
	changeAdded    changeType = "added"
	changeRemoved  changeType = "removed"
	changeModified changeType = "modified"
)

type versionChange string

const (
	versionUpgrade         versionChange = "upgrade"
	versionDowngrade       versionChange = "downgrade"
	versionEqualPrecedence versionChange = "equalPrecedence"
	versionUnchanged       versionChange = "unchanged"
	versionUnknown         versionChange = "unknown"
)

var exactTriple = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func classifyVersionChange(row diff.RequirementChange) versionChange {
	if row.Before == row.After {
		return versionUnchanged
	}
	before, after := row.Before, row.After
	switch row.Manager() {
	case "npm", "mise":
		if !exactTriple.MatchString(before) || !exactTriple.MatchString(after) {
			return versionUnknown
		}
		before, after = "v"+before, "v"+after
	}
	if !semver.IsValid(before) || !semver.IsValid(after) {
		return versionUnknown
	}
	switch semver.Compare(before, after) {
	case -1:
		return versionUpgrade
	case 1:
		return versionDowngrade
	default:
		return versionEqualPrecedence
	}
}

func versionText(value string) string {
	if value == "" || strings.ContainsAny(value, `"→`) || strings.TrimSpace(value) != value {
		return strconv.Quote(value)
	}
	return diffText(value)
}

func diffVersions(row diffChange) (string, string) {
	switch row.ChangeType {
	case changeAdded:
		return "+", versionText(row.After.Value)
	case changeRemoved:
		return "-", versionText(row.Before.Value)
	}
	if *row.VersionChange == versionUnchanged {
		return "=", versionText(row.Before.Value) + " (version unchanged)"
	}
	pair := versionText(row.Before.Value) + " → " + versionText(row.After.Value)
	switch *row.VersionChange {
	case versionUpgrade:
		return "↑", pair
	case versionDowngrade:
		return "↓", pair
	case versionEqualPrecedence:
		return "=", pair + " (equal precedence)"
	default:
		return "?", pair + " (version ordering unknown)"
	}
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
