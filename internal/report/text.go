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
	rows := report.Changes
	path := ""
	for _, row := range rows {
		if path != row.PackageFile {
			if out.Len() > 0 {
				out.WriteByte('\n')
			}
			path = row.PackageFile
			fmt.Fprintln(&out, QuoteText(path))
		}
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
	if *row.VersionChange == VersionUnchanged {
		return "=", versionText(row.Before.Value) + " (version unchanged)"
	}
	pair := versionText(row.Before.Value) + " → " + versionText(row.After.Value)
	switch *row.VersionChange {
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
