package report

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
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
