package report

import (
	"fmt"
	"slices"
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
	if report.Replay != nil {
		fmt.Fprintf(&out, "Enabled checks: %s\n", strings.Join(report.Replay.Enabled, ", "))
		if mode := report.Replay.LockMode; mode != "" {
			fmt.Fprintf(&out, "Mise lock mode: %s\n", mode)
		}
	}
	if scope := report.Scope; scope != nil {
		fmt.Fprintf(&out, "Mise checks: task tools enabled, min_version %t, lock %s\n", scope.MiseMinVersion, scope.MiseLock)
	}
	if len(report.MiseLockDirs) > 0 {
		paths := make([]string, len(report.MiseLockDirs))
		for i, path := range report.MiseLockDirs {
			paths[i] = strconv.Quote(path)
		}
		fmt.Fprintf(&out, "Selected mise lock directories: %s\n", strings.Join(paths, ", "))
	}
	incomplete := !report.Complete
	if incomplete {
		out.WriteString("Comparison incomplete\n")
	}
	lockByConfig := make(map[string]string)
	if lock := report.MiseLock; report.Replay != nil && lock != nil {
		if len(lock.Updates) > 0 {
			lockByConfig[groupedConfig] = lock.Path
		} else if lock.Status == "incomplete" {
			fmt.Fprintf(&out, "Incomplete mise comparison for %s.\n", QuoteText(lock.Path))
		}
	}
	for _, pair := range report.MisePairs {
		if len(pair.ConfigPaths) == 1 && len(pair.Updates) > 0 {
			lockByConfig[pair.ConfigPaths[0]] = pair.LockPath
		}
	}
	toolCount := 0
	path := ""
	taskSection := false
	heading := func(file string, task bool) {
		if path != file || taskSection != task {
			taskSection = task
			if out.Len() > 0 {
				out.WriteByte('\n')
			}
			path = file
			fmt.Fprintln(&out, QuoteText(path))
			if lock, ok := lockByConfig[file]; ok && !task {
				fmt.Fprintf(&out, "  lockfile: %s\n", QuoteText(lock))
			}
		}
	}
	// Merge each ordered group with ordinary changes without copying rows.
	rows := report.Changes
	writeRow := func(row Change) {
		heading(row.PackageFile, row.Task != nil)
		marker, versions := diffVersions(row)
		name := QuoteText(row.DepName)
		if row.Task != nil {
			name = fmt.Sprintf("task %q tool %q", *row.Task, row.DepName)
		} else if row.Check == workflowCheck {
			name = fmt.Sprintf("job %q action %q", row.JobID, row.DepName)
		} else if row.Check == imageCheck {
			name = fmt.Sprintf("image %q", row.DepName)
			if row.Stage != "" {
				name = fmt.Sprintf("stage %q %s", row.Stage, name)
			}
		} else if typ := row.DisplayType(); typ != "require" {
			name = typ + ":" + name
		}
		if row.Before != nil && row.After != nil && row.Before.DepType != row.After.DepType {
			versions += fmt.Sprintf(" (type: %s to %s)", row.Before.DepType, row.After.DepType)
		}
		fmt.Fprintf(&out, "  %s %s  %s\n", marker, name, versions)
	}
	beforeTool := func(file, name string) {
		for len(rows) > 0 {
			row := rows[0]
			if row.Task != nil || row.PackageFile > file || row.PackageFile == file && row.DepName > name {
				break
			}
			writeRow(row)
			rows = rows[1:]
		}
		heading(file, false)
		toolCount++
	}
	if report.MiseLock != nil {
		for _, update := range report.MiseLock.Updates {
			beforeTool(groupedConfig, update.Name)
			update.writeText(&out)
		}
	}
	pairs := report.MisePairs
	if len(report.MiseLockDirs) > 0 {
		pairs = slices.Clone(pairs)
		slices.SortFunc(pairs, func(a, b MisePair) int {
			key := func(pair MisePair) string {
				if len(pair.ConfigPaths) > 0 {
					return pair.ConfigPaths[0]
				}
				return pair.LockPath
			}
			if cmp := strings.Compare(key(a), key(b)); cmp != 0 {
				return cmp
			}
			return strings.Compare(a.LockPath, b.LockPath)
		})
	}
	for _, pair := range pairs {
		for _, update := range pair.Updates {
			beforeTool(pair.ConfigPaths[0], update.Name)
			fmt.Fprintf(&out, "  tools:%s\n    requested  %s\n    locked     %s\n",
				QuoteText(update.Name), lockPair(update.Requested.Before, update.Requested.After), lockPair(update.Locked.Before, update.Locked.After))
		}
	}
	for _, row := range rows {
		writeRow(row)
	}
	for _, pair := range report.MisePairs {
		if pair.Status == "incomplete" && len(pair.Updates) == 0 {
			fmt.Fprintf(&out, "Incomplete mise comparison for %s", QuoteText(pair.LockPath))
			if len(pair.ConfigPaths) > 0 {
				fmt.Fprintf(&out, " (%s)", QuoteText(strings.Join(pair.ConfigPaths, ", ")))
			}
			out.WriteString(".\n")
		}
		if pair.Status == "unavailable" {
			fmt.Fprintf(&out, "Mise lock data unavailable for %s.\n", QuoteText(pair.LockPath))
		}
	}
	if report.MiseLock != nil && report.MiseLock.Status == "unavailable" {
		if out.Len() > 0 {
			out.WriteByte('\n')
		}
		out.WriteString("Mise lock data unavailable.\n")
	}
	if report.Custom != nil {
		report.Custom.writeText(&out, report.Diagnostics)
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
	if report.Custom != nil && len(report.Custom.Changes) > 0 {
		totals = append(totals, countLabel(len(report.Custom.Changes), "custom manager result"))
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
