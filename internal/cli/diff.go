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

	"github.com/gkzz/vee/internal/staged"
	"golang.org/x/mod/semver"
)

func runDiff(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	const help = "Usage: vee diff --staged"
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		if _, err := fmt.Fprintln(stdout, help); err != nil {
			return 1
		}
		return 0
	}
	if len(args) != 1 || args[0] != "--staged" {
		fmt.Fprintln(stderr, help)
		return 2
	}
	changes, err := staged.ReadChanges(ctx)
	if err != nil {
		fmt.Fprintf(stderr, "Cannot compare staged requirements: %s\n", diffText(err.Error()))
		return 1
	}
	report := formatDiff(changes)
	if issue := changes.RevalidationIssue(); issue != "" {
		fmt.Fprintf(stderr, "Cannot verify Git snapshot (%s). Please retry.\n", diffText(issue))
		return 1
	}
	if _, err := io.WriteString(stdout, report); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if len(changes.ComparisonIssues) > 0 {
		for _, name := range slices.Sorted(maps.Keys(changes.ComparisonIssues)) {
			fmt.Fprintf(stderr, "%s: %s\n", diffText(name), changes.ComparisonIssues[name])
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

func formatDiff(changes staged.Changes) string {
	var out strings.Builder
	incomplete := len(changes.ComparisonIssues) > 0
	if incomplete {
		out.WriteString("Comparison incomplete\n")
	}
	rows := slices.Clone(changes.Requirements)
	slices.SortFunc(rows, func(a, b staged.RequirementChange) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Module, b.Module))
	})
	count := 0
	path := ""
	for _, row := range rows {
		if _, blocked := changes.ComparisonIssues[row.Path]; blocked {
			continue
		}
		if path != row.Path {
			if out.Len() > 0 {
				out.WriteByte('\n')
			}
			path = row.Path
			fmt.Fprintln(&out, diffText(path))
		}
		marker, versions := diffVersions(row.Before, row.After)
		fmt.Fprintf(&out, "  %s %s  %s\n", marker, diffText(row.Module), versions)
		count++
	}
	if incomplete {
		return out.String()
	}
	switch count {
	case 0:
		return "No Go requirement changes.\n"
	case 1:
		out.WriteString("\n1 changed requirement\n")
	default:
		fmt.Fprintf(&out, "\n%d changed requirements\n", count)
	}
	return out.String()
}

func diffVersions(before, after string) (string, string) {
	if before == "" {
		return "+", diffText(after)
	}
	if after == "" {
		return "-", diffText(before)
	}
	pair := diffText(before) + " → " + diffText(after)
	if !semver.IsValid(before) || !semver.IsValid(after) {
		return "?", pair + " (version ordering unknown)"
	}
	switch semver.Compare(before, after) {
	case -1:
		return "↑", pair
	case 1:
		return "↓", pair
	default:
		return "=", pair + " (equal precedence)"
	}
}
