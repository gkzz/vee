package report

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

// ErrCustomJSON prevents a report from silently dropping custom checks.
var ErrCustomJSON = errors.New("custom managers require text output. Run without --json.")

// CustomResults is present even when the configured managers find no changes.
type CustomResults struct {
	Changes []CustomChange
}

type CustomChange struct {
	Path, Name    string
	Before, After map[string]int
}

func writeCounts(out *strings.Builder, counts map[string]int) {
	if len(counts) == 0 {
		out.WriteString("none")
	}
	for i, version := range slices.Sorted(maps.Keys(counts)) {
		if i > 0 {
			out.WriteString(", ")
		}
		fmt.Fprintf(out, "%q × %d", version, counts[version])
	}
	out.WriteByte('\n')
}

func (c *CustomResults) writeText(out *strings.Builder) {
	for _, change := range c.Changes {
		fmt.Fprintf(out, "\n%s\n  custom manager %q (regex)\n    before: ", QuoteText(change.Path), change.Name)
		writeCounts(out, change.Before)
		out.WriteString("    after: ")
		writeCounts(out, change.After)
	}
}

// customRecord converts an occurrence-count change for internal replay experiments.
// The public v6 writer remains gated on the coordinated migration.
func customRecord(change CustomChange) record {
	return record{"packageFile": change.Path, "name": change.Name, "before": nonNilCounts(change.Before), "after": nonNilCounts(change.After)}
}

func nonNilCounts(counts map[string]int) map[string]int {
	if counts == nil {
		return map[string]int{}
	}
	return counts
}

func readCustomRecord(item raw) (CustomChange, error) {
	var change CustomChange
	if !utf8.Valid(item) {
		return change, errors.New("invalid custom record encoding")
	}
	var before, after map[string]int
	if err := decodeRecord(item, targets{"packageFile": &change.Path, "name": &change.Name, "before": &before, "after": &after}, nil); err != nil {
		return change, err
	}
	if !fs.ValidPath(change.Path) || change.Path == "." || strings.ContainsAny(change.Path, "\\\x00") || change.Name == "" {
		return change, errors.New("invalid custom manager identity")
	}
	for _, counts := range []map[string]int{before, after} {
		if counts == nil {
			return change, errors.New("missing custom version counts")
		}
		remaining := 10000 // Full matches per manager, path and snapshot.
		for version, count := range counts {
			if version == "" || count < 1 || count > remaining {
				return change, errors.New("invalid custom version count")
			}
			remaining -= count
		}
	}
	change.Before, change.After = before, after
	return change, nil
}
