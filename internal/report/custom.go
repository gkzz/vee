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
func customRecord(change CustomChange) (record, error) {
	// JSON encoding replaces invalid bytes with U+FFFD, which can merge map keys.
	if !utf8.ValidString(change.Path) || !utf8.ValidString(change.Name) {
		return nil, errors.New("invalid UTF-8 in custom manager identity")
	}
	for _, counts := range []map[string]int{change.Before, change.After} {
		for version := range counts {
			if !utf8.ValidString(version) {
				return nil, errors.New("invalid UTF-8 in custom version")
			}
		}
	}
	return record{"packageFile": change.Path, "name": change.Name, "before": nonNilCounts(change.Before), "after": nonNilCounts(change.After)}, nil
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

func customRecords(results *CustomResults) ([]record, error) {
	if results == nil {
		return nil, errors.New("missing custom results")
	}
	records := make([]record, 0, len(results.Changes))
	for i, change := range results.Changes {
		item, err := customRecord(change)
		if err != nil {
			return nil, fmt.Errorf("customChanges[%d]: %w", i, err)
		}
		records = append(records, item)
	}
	return records, nil
}

func readCustomRecords(items []raw) (*CustomResults, error) {
	if items == nil {
		return nil, errors.New("missing custom records")
	}
	results := &CustomResults{Changes: make([]CustomChange, 0, len(items))}
	seen := make(map[[2]string]bool, len(items))
	for i, item := range items {
		change, err := readCustomRecord(item)
		if err != nil {
			return nil, fmt.Errorf("customChanges[%d]: %w", i, err)
		}
		key := [2]string{change.Name, change.Path}
		if seen[key] {
			return nil, fmt.Errorf("customChanges[%d]: duplicate manager and path", i)
		}
		seen[key] = true
		if maps.Equal(change.Before, change.After) {
			return nil, fmt.Errorf("customChanges[%d]: unchanged version distribution", i)
		}
		results.Changes = append(results.Changes, change)
	}
	return results, nil
}
