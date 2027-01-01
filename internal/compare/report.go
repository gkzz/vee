// Package compare classifies declaration changes and builds dependency reports.
// Build converts a diff.Result into a report.Report without reading Git snapshots.
//
// See docs/specs/internal/compare/README.md for the package specification.
package compare

import (
	"cmp"
	"maps"
	"regexp"
	"slices"

	"github.com/gkzz/vee/internal/diff"
	"github.com/gkzz/vee/internal/report"
	"golang.org/x/mod/semver"
)

// Build turns confirmed changes and comparison issues into a deterministic report.
func Build(changes diff.Result) report.Report {
	return build(changes, false)
}

func build(changes diff.Result, v6 bool) report.Report {
	result := report.Report{
		SchemaVersion: 1,
		Complete:      len(changes.ComparisonIssues) == 0,
		Changes:       make([]report.Change, 0, len(changes.Requirements)),
		Diagnostics:   []report.Diagnostic{},
	}
	if len(changes.CustomNames) > 0 {
		result.Custom = &report.CustomResults{}
		for _, change := range changes.Custom {
			result.Custom.Changes = append(result.Custom.Changes, report.CustomChange(change))
		}
	}
	if changes.MisePairs != nil {
		result.SchemaVersion = 3
		if len(changes.MiseLockDirs) > 0 {
			result.SchemaVersion = 4
			result.MiseLockDirs = changes.MiseLockDirs
		}
		result.MisePairs = make([]report.MisePair, 0, len(changes.MisePairs))
		for _, lock := range changes.MisePairs {
			pair := report.MisePair{
				ConfigPaths: lock.ConfigPaths, LockPath: lock.LockPath, Status: lock.Status,
				Updates: make([]report.PairUpdate, 0, len(lock.Updates)),
			}
			for _, u := range lock.Updates {
				pair.Updates = append(pair.Updates, report.PairUpdate{
					Name:      u.Name,
					Requested: pairVersions(u.RequestedBefore, u.RequestedAfter),
					Locked:    pairVersions(u.LockedBefore, u.LockedAfter),
				})
			}
			result.MisePairs = append(result.MisePairs, pair)
		}
	} else if lock := changes.MiseLock; lock != nil {
		result.SchemaVersion = 2
		result.MiseLock = &report.MiseLock{Path: diff.MiseLockPath, Status: lock.Status, Updates: make([]report.ToolUpdate, 0, len(lock.Updates))}
		for _, u := range lock.Updates {
			result.MiseLock.Updates = append(result.MiseLock.Updates, report.ToolUpdate{
				Name: u.Name, RequestedBefore: u.RequestedBefore, RequestedAfter: u.RequestedAfter,
				LockedBefore: u.LockedBefore, LockedAfter: u.LockedAfter,
				VersionChange: classifyVersions("mise", u.RequestedBefore, u.RequestedAfter),
			})
		}
	}
	if changes.MiseTaskTools {
		mode := "off"
		if result.MisePairs != nil {
			mode = "expanded"
		} else if result.MiseLock != nil {
			mode = "fixed"
		}
		result.SchemaVersion = 5
		result.Scope = &report.Scope{MiseTaskTools: true, MiseMinVersion: changes.MiseMinVersion, MiseLock: mode}
	}
	for _, row := range changes.Requirements {
		c := report.Change{Manager: row.Manager(), PackageFile: row.Path, DepName: row.Module}
		c.JobID, c.Stage = row.JobID, row.Stage
		if row.BeforeType == "taskTools" || row.AfterType == "taskTools" {
			c.Task = &row.Task
		}
		if row.BeforeType != "" {
			c.Before = &report.Declaration{DepType: row.BeforeType, Value: row.Before}
		}
		if row.AfterType != "" {
			c.After = &report.Declaration{DepType: row.AfterType, Value: row.After}
		}
		switch {
		case c.Before == nil:
			c.ChangeType = report.ChangeAdded
		case c.After == nil:
			c.ChangeType = report.ChangeRemoved
		default:
			c.ChangeType = report.ChangeModified
			direction := classifyVersionChange(row)
			c.VersionChange = &direction
		}
		if c.Manager == "dockerfile" && !setImageDetails(&c) {
			result.Complete = false
			result.Diagnostics = append(result.Diagnostics, report.Diagnostic{PackageFile: c.PackageFile, Code: "dockerfileImageUnsupported", Message: "Cannot compare a Dockerfile base image.", Context: &report.DiagnosticContext{Check: "dockerfile.base-image", Stage: c.Stage}})
			continue
		}
		result.Changes = append(result.Changes, c)
	}
	slices.SortStableFunc(result.Changes, func(a, b report.Change) int {
		if a.Task != nil && b.Task != nil {
			return cmp.Or(cmp.Compare(a.PackageFile, b.PackageFile), cmp.Compare(*a.Task, *b.Task), cmp.Compare(a.DepName, b.DepName))
		}
		if a.Task != nil {
			return 1
		}
		if b.Task != nil {
			return -1
		}
		if c := cmp.Compare(a.PackageFile, b.PackageFile); c != 0 {
			return c
		}
		if a.Manager == "npm" {
			if c := cmp.Compare(a.DisplayType(), b.DisplayType()); c != 0 {
				return c
			}
		}
		return cmp.Or(cmp.Compare(a.DepName, b.DepName), cmp.Compare(a.DisplayType(), b.DisplayType()))
	})
	for _, name := range slices.Sorted(maps.Keys(changes.ComparisonIssues)) {
		for _, issue := range changes.ComparisonIssues[name] {
			diagnostic := report.Diagnostic{PackageFile: name, Code: issue.Code, Message: issue.Message}
			if v6 && issue.Code == "customManagerIncomplete" {
				diagnostic.Context = &report.DiagnosticContext{Check: "custom.regex", CustomName: issue.CustomName, CustomReason: issue.CustomReason}
			} else if v6 {
				diagnostic.Context = &report.DiagnosticContext{Check: diagnosticOwner(name, issue.Code, changes.GitHubActions), Task: issue.Task, DepName: issue.DepName,
					JobID: issue.JobID, Stage: issue.Stage,
				}
			}
			result.Diagnostics = append(result.Diagnostics, diagnostic)
			// A blocked Dockerfile.yml under .github/workflows prevents both checks.
			if v6 && changes.GitHubActions && changes.Dockerfile && (issue.Code == "nonRegularManifest" || issue.Code == "manifestAbsenceUnverified") && report.IsWorkflowPath(name) && report.IsDockerfilePath(name) {
				diagnostic.Context = &report.DiagnosticContext{Check: "dockerfile.base-image"}
				result.Diagnostics = append(result.Diagnostics, diagnostic)
			}
		}
	}
	return result
}

func pairVersions(before, after string) report.PairVersions {
	return report.PairVersions{Before: before, After: after, Changed: before != after}
}

var exactTriple = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func classifyVersionChange(row diff.RequirementChange) report.VersionChange {
	if row.Manager() == "dockerfile" || row.Manager() == "github-actions" {
		return report.VersionUnknown
	}
	return classifyVersions(row.Manager(), row.Before, row.After)
}

func classifyVersions(manager, before, after string) report.VersionChange {
	if before == after {
		return report.VersionUnchanged
	}
	switch manager {
	case "npm", "mise":
		if !exactTriple.MatchString(before) || !exactTriple.MatchString(after) {
			return report.VersionUnknown
		}
		before, after = "v"+before, "v"+after
	}
	if !semver.IsValid(before) || !semver.IsValid(after) {
		return report.VersionUnknown
	}
	switch semver.Compare(before, after) {
	case -1:
		return report.VersionUpgrade
	case 1:
		return report.VersionDowngrade
	default:
		return report.VersionEqualPrecedence
	}
}
