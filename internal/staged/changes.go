// Package staged reads dependency changes from staged or committed snapshots.
//
// See docs/specs/internal/staged/README.md for the package specification.
package staged

import (
	"context"
	"iter"
	"reflect"
	"slices"

	"github.com/gkzz/vee/internal/diff"
)

type Changes struct {
	diff.Result
	reader   gitReader
	snapshot gitSnapshot
}

// ResolveOptions returns the effective scope for both snapshots from CLI
// options and the baseline blob. A nil resolver skips project settings.
type ResolveOptions func(diff.Options, string) (diff.Options, error)

func ReadChanges(ctx context.Context, options diff.Options, resolve ResolveOptions) (Changes, error) {
	return ReadChangesWithSettingsPath(ctx, options, resolve, "")
}

// ReadChangesWithSettingsPath captures and compares staged changes. If resolve
// is non-nil, settingsPath selects the baseline Git blob to resolve options
// from. An empty path preserves optional root .veerc.json behavior.
func ReadChangesWithSettingsPath(ctx context.Context, options diff.Options, resolve ResolveOptions, settingsPath string) (Changes, error) {
	return compareCaptured(CaptureStaged(ctx, options, resolve, settingsPath))
}

// CaptureStaged prepares the same snapshot for planning and comparison.
func CaptureStaged(ctx context.Context, options diff.Options, resolve ResolveOptions, settingsPath string) (Changes, error) {
	reader, err := newGitReader(ctx, stagedBudget())
	if err != nil {
		return Changes{}, err
	}
	reader.options = options
	reader.resolve = resolve
	reader.settingsPath = settingsPath
	reader.phase = "capture"
	snapshot, err := reader.capture()
	if err != nil {
		return Changes{}, err
	}
	reader.phase = "comparison"
	return Changes{reader: reader, snapshot: snapshot}, nil
}

func compareCaptured(changes Changes, err error) (Changes, error) {
	if err != nil {
		return Changes{}, err
	}
	return changes.Compare()
}

// PlannedChecks lists candidates without reading dependency blobs.
func (changes Changes) PlannedChecks() (iter.Seq[diff.PlannedCheck], error) {
	s := changes.snapshot
	return changes.reader.plan.PlannedChecks(diffInventory(s.before), diffInventory(s.after), s.changed)
}

// MissingMiseDirs returns selected directories absent from both snapshots.
func (changes Changes) MissingMiseDirs() []string {
	return slices.Clone(changes.snapshot.missingDirs)
}

// Compare runs the checks selected during capture.
func (changes Changes) Compare() (Changes, error) {
	reader, snapshot := changes.reader, changes.snapshot
	var err error
	changes.Result, err = reader.plan.CompareWithPreflight(diffInventory(snapshot.before), diffInventory(snapshot.after), snapshot.changed, reader.readBlob, reader.customBlobsFit)
	if err != nil {
		return Changes{}, err
	}
	for _, dir := range snapshot.missingDirs {
		changes.ComparisonIssues[dir] = append(changes.ComparisonIssues[dir], diff.ComparisonIssue{Code: "miseLockDirectoryMissing", Message: "Selected mise directory is absent from both Git snapshots. Check the directory name."})
	}
	return changes, nil
}

func diffInventory(entries map[string]entry) diff.Inventory {
	files := make(diff.Inventory, len(entries))
	for name, value := range entries {
		files[name] = diff.Entry{ID: value.oid, Regular: value.regular()}
	}
	return files
}

// RevalidationIssue checks that the comparison still describes the same HEAD and index.
func (changes Changes) RevalidationIssue() string {
	if changes.snapshot.committed {
		return ""
	}
	// The HEAD identity covers the immutable settings blob.
	changes.reader.resolve = nil
	changes.reader.phase = "revalidation"
	current, err := changes.reader.capture()
	switch {
	case err != nil:
		return "snapshot_revalidation_failed: " + err.Error()
	case !reflect.DeepEqual(changes.snapshot, current):
		return "snapshot_changed_during_review"
	default:
		if err := changes.reader.check("release report"); err != nil {
			return "snapshot_revalidation_failed: " + err.Error()
		}
		return ""
	}
}
