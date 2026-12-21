package report

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// Git paths and manifest values can contain terminal control characters.
func QuoteText(value string) string {
	if strings.IndexFunc(value, func(r rune) bool { return !unicode.IsPrint(r) || r == unicode.ReplacementChar }) >= 0 {
		return strconv.Quote(value)
	}
	return value
}

// Text renders the default text output. Call [Report.ValidateEncoding] first.
// Each addition requires After, each removal requires Before, and each
// modification requires Before, After and VersionChange. Text can panic
// if any required pointer is nil.
func (report Report) Text() string {
	var out strings.Builder
	incomplete := !report.Complete
	if incomplete {
		out.WriteString("Comparison incomplete\n")
	}
	var updates []ToolUpdate
	if report.MiseLock != nil {
		updates = report.MiseLock.Updates
	}
	toolCount := len(updates)
	path := ""
	heading := func(file string) {
		if path != file {
			if out.Len() > 0 {
				out.WriteByte('\n')
			}
			path = file
			fmt.Fprintln(&out, QuoteText(path))
		}
	}
	// Merge the two ordered lists for display without changing the JSON rows.
	for _, row := range report.Changes {
		for len(updates) > 0 && updates[0].precedes(row) {
			heading(groupedConfig)
			updates[0].writeText(&out)
			updates = updates[1:]
		}
		heading(row.PackageFile)
		marker, versions := diffVersions(row)
		name := QuoteText(row.DepName)
		if typ := row.DisplayType(); typ != "require" {
			name = typ + ":" + name
		}
		if row.Before != nil && row.After != nil && row.Before.DepType != row.After.DepType {
			versions += fmt.Sprintf(" (type: %s to %s)", row.Before.DepType, row.After.DepType)
		}
		fmt.Fprintf(&out, "  %s %s  %s\n", marker, name, versions)
	}
	for _, update := range updates {
		heading(groupedConfig)
		update.writeText(&out)
	}
	if report.MiseLock != nil && report.MiseLock.Status == "unavailable" {
		if out.Len() > 0 {
			out.WriteByte('\n')
		}
		out.WriteString("Mise lock data unavailable.\n")
	}
	if incomplete {
		return out.String()
	}
	var totals []string
	if toolCount > 0 {
		totals = append(totals, countLabel(toolCount, "tool update"))
	}
	if len(report.Changes) > 0 {
		totals = append(totals, countLabel(len(report.Changes), "changed requirement"))
	}
	if len(totals) == 0 {
		out.WriteString("No dependency changes.\n")
	} else {
		fmt.Fprintf(&out, "\n%s\n", strings.Join(totals, ", "))
	}
	return out.String()
}

func countLabel(count int, label string) string {
	if count != 1 {
		label += "s"
	}
	return strconv.Itoa(count) + " " + label
}

func versionText(value string) string {
	if value == "" || strings.ContainsAny(value, `"→`) || strings.TrimSpace(value) != value {
		return strconv.Quote(value)
	}
	return QuoteText(value)
}

func diffVersions(row Change) (string, string) {
	switch row.ChangeType {
	case ChangeAdded:
		return "+", versionText(row.After.Value)
	case ChangeRemoved:
		return "-", versionText(row.Before.Value)
	}
	return versionPair(row.Before.Value, row.After.Value, *row.VersionChange)
}

func versionPair(before, after string, change VersionChange) (string, string) {
	if change == VersionUnchanged {
		return "=", versionText(before) + " (version unchanged)"
	}
	pair := versionText(before) + " → " + versionText(after)
	switch change {
	case VersionUpgrade:
		return "↑", pair
	case VersionDowngrade:
		return "↓", pair
	case VersionEqualPrecedence:
		return "=", pair + " (equal precedence)"
	default:
		return "?", pair + " (version ordering unknown)"
	}
}
