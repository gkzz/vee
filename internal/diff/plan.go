package diff

import (
	"path"
	"slices"

	"github.com/gkzz/vee/internal/manager"
)

// Plan is the immutable set of checks used to capture and compare one pair of
// snapshots. Prepare it after resolving baseline settings and reuse it during
// staged snapshot revalidation.
type Plan struct {
	options Options
	checks  manager.Checks
}

// Prepare builds checks from the effective settings for both snapshots.
func Prepare(options Options) Plan {
	options.MiseLockDirs = slices.Clone(options.MiseLockDirs)
	options.CustomManagers = slices.Clone(options.CustomManagers)
	return Plan{
		options: options,
		checks: manager.NewChecks(manager.Settings{
			Custom:        options.CustomManagers,
			GitHubActions: options.GitHubActions,
			Dockerfile:    options.Dockerfile,
		}),
	}
}

// MiseLockDirs returns a private copy of the directories selected for this comparison.
func (p Plan) MiseLockDirs() []string {
	return slices.Clone(p.options.MiseLockDirs)
}

// NeedsSnapshotPath includes supporting files even when they have no
// standalone check.
func (p Plan) NeedsSnapshotPath(name string) bool {
	selection := p.checks.Select(name)
	return len(selection.Custom) > 0 || selection.Direct() || selection.Supporting() || isManifestPath(name) ||
		path.Base(name) == "go.work" || p.options.IsMiseLockPath(name)
}

func isManifestPath(name string) bool {
	base := path.Base(name)
	return base == "go.mod" || base == "package.json" || IsMisePath(name)
}

func evaluateChecks(selection manager.Selection, name string, before, after Inventory, read func(string) (string, error)) ([]RequirementChange, []ComparisonIssue, error) {
	var blobs [2][]byte
	for i, files := range []Inventory{before, after} {
		entry, ok := files[name]
		if !ok {
			if obscuringPath(files, name) != "" {
				return nil, []ComparisonIssue{{Code: "manifestAbsenceUnverified", Message: "cannot confirm manifest absence"}}, nil
			}
			continue
		}
		if !entry.Regular {
			return nil, []ComparisonIssue{{Code: "nonRegularManifest", Message: "not a regular file"}}, nil
		}
		raw, err := read(entry.ID)
		if err != nil {
			return nil, nil, err
		}
		blobs[i] = []byte(raw)
	}
	changes, issues := selection.Evaluate(name, blobs[0], blobs[1])
	rows := make([]RequirementChange, 0, len(changes))
	for _, change := range changes {
		row := RequirementChange{Path: name, Module: change.Module, JobID: change.JobID, Stage: change.Stage, Before: change.Before, After: change.After}
		if change.Before != "" {
			row.BeforeType = change.Kind
		}
		if change.After != "" {
			row.AfterType = change.Kind
		}
		rows = append(rows, row)
	}
	gaps := make([]ComparisonIssue, len(issues))
	for i, issue := range issues {
		gaps[i].Code, gaps[i].Message = issue.Code, issue.Message
		gaps[i].JobID, gaps[i].Stage = issue.JobID, issue.Stage
	}
	return rows, gaps, nil
}
