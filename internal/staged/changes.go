// Package staged reads dependency changes from staged or committed snapshots.
//
// See docs/specs/internal/staged/README.md for the package specification.
package staged

import (
	"context"
	"reflect"

	"github.com/gkzz/vee/internal/diff"
)

type Changes struct {
	diff.Result
	reader   gitReader
	snapshot gitSnapshot
}

// ApplySettings validates a baseline blob and fills in options omitted by the caller.
type ApplySettings func(*diff.Options, string) error

func ReadChanges(ctx context.Context, options diff.Options, apply ApplySettings) (Changes, error) {
	reader, err := newGitReader(ctx, stagedBudget())
	if err != nil {
		return Changes{}, err
	}
	reader.options = options
	reader.phase = "capture"
	snapshot, err := reader.capture(apply)
	if err != nil {
		return Changes{}, err
	}
	reader.phase = "comparison"
	return compareSnapshot(reader, snapshot)
}

func compareSnapshot(reader gitReader, snapshot gitSnapshot) (Changes, error) {
	changes := Changes{
		reader:   reader,
		snapshot: snapshot,
	}
	var err error
	changes.Result, err = reader.options.Compare(diffInventory(snapshot.before), diffInventory(snapshot.after), snapshot.changed, reader.readBlob)
	return changes, err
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
	changes.reader.phase = "revalidation"
	current, err := changes.reader.capture(nil)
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
