package cli

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/gkzz/vee/internal/diff"
	"github.com/gkzz/vee/internal/staged"
	"golang.org/x/mod/semver"
)

const diffUsage = "Usage: vee diff --staged [--format text|json]\n       vee diff A...B [--format text|json]"

func runDiff(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		if _, err := fmt.Fprintln(stdout, diffUsage); err != nil {
			return 1
		}
		return 0
	}
	format := "text"
	if len(args) == 3 && args[1] == "--format" {
		format = args[2]
		args = args[:1]
	}
	if len(args) != 1 || (format != "text" && format != "json") {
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
		fmt.Fprintf(stderr, "Cannot compare %s requirements: %s\n", source, diffText(err.Error()))
		return 1
	}
	var report string
	if format == "json" {
		report, err = formatDiffJSON(changes)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	} else {
		report = formatDiff(changes)
	}
	if issue := changes.RevalidationIssue(); issue != "" {
		fmt.Fprintf(stderr, "Cannot verify Git snapshot (%s). Please retry.\n", diffText(issue))
		return 1
	}
	if _, err := io.WriteString(stdout, report); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if len(changes.ComparisonIssues) > 0 {
		if format == "json" {
			return 1
		}
		for _, name := range slices.Sorted(maps.Keys(changes.ComparisonIssues)) {
			fmt.Fprintf(stderr, "%s: %s\n", diffText(name), changes.ComparisonIssues[name][0].Message)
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

func diffRows(changes staged.Changes) []diff.RequirementChange {
	rows := slices.DeleteFunc(slices.Clone(changes.Requirements), func(row diff.RequirementChange) bool {
		_, blocked := changes.ComparisonIssues[row.Path]
		return blocked
	})
	slices.SortFunc(rows, func(a, b diff.RequirementChange) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Module, b.Module))
	})
	return rows
}

func formatDiff(changes staged.Changes) string {
	var out strings.Builder
	incomplete := len(changes.ComparisonIssues) > 0
	if incomplete {
		out.WriteString("Comparison incomplete\n")
	}
	rows := diffRows(changes)
	path := ""
	for _, row := range rows {
		if path != row.Path {
			if out.Len() > 0 {
				out.WriteByte('\n')
			}
			path = row.Path
			fmt.Fprintln(&out, diffText(path))
		}
		marker, versions := diffVersions(row.Before, row.After)
		fmt.Fprintf(&out, "  %s %s  %s\n", marker, diffText(row.Module), versions)
	}
	if incomplete {
		return out.String()
	}
	switch len(rows) {
	case 0:
		return "No Go requirement changes.\n"
	case 1:
		out.WriteString("\n1 changed requirement\n")
	default:
		fmt.Fprintf(&out, "\n%d changed requirements\n", len(rows))
	}
	return out.String()
}

type diffKind string

const (
	diffAdded     diffKind = "added"
	diffRemoved   diffKind = "removed"
	diffUpgrade   diffKind = "upgrade"
	diffDowngrade diffKind = "downgrade"
	diffEqual     diffKind = "equal_precedence"
	diffUnknown   diffKind = "unknown"
)

func classifyDiff(before, after string) diffKind {
	switch {
	case before == "":
		return diffAdded
	case after == "":
		return diffRemoved
	case !semver.IsValid(before) || !semver.IsValid(after):
		return diffUnknown
	}
	switch semver.Compare(before, after) {
	case -1:
		return diffUpgrade
	case 1:
		return diffDowngrade
	default:
		return diffEqual
	}
}

func diffVersions(before, after string) (string, string) {
	kind := classifyDiff(before, after)
	switch kind {
	case diffAdded:
		return "+", diffText(after)
	case diffRemoved:
		return "-", diffText(before)
	}
	pair := diffText(before) + " → " + diffText(after)
	switch kind {
	case diffUpgrade:
		return "↑", pair
	case diffDowngrade:
		return "↓", pair
	case diffEqual:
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
