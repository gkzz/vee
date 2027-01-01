package report

import (
	"errors"
	"fmt"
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

func (c *CustomResults) writeText(out *strings.Builder, diagnostics []Diagnostic) {
	matchLoss := make(map[[2]string]bool, len(diagnostics))
	for _, issue := range diagnostics {
		ctx := issue.Context
		if issue.Code == "customManagerIncomplete" && ctx != nil && ctx.Check == customCheck && ctx.CustomReason == "possible match loss" {
			matchLoss[[2]string{issue.PackageFile, ctx.CustomName}] = true
		}
	}
	for _, change := range c.Changes {
		fmt.Fprintf(out, "\n%s\n  custom manager %q (regex)\n    before: ", QuoteText(change.Path), change.Name)
		writeCounts(out, change.Before)
		out.WriteString("    after: ")
		writeCounts(out, change.After)
		if matchLoss[[2]string{change.Path, change.Name}] {
			out.WriteString("    warning: possible match loss\n")
		}
	}
}

// The report package cannot import custommanager. Keep this replay limit
// aligned with the extraction threshold in docs/specs/custom-managers.md.
const customMatchLimit = 10000

func validateCustomChange(c CustomChange) error {
	if !validPackageFile(c.Path) || c.Name == "" || !utf8.ValidString(c.Name) {
		return errors.New("invalid custom manager identity")
	}
	for _, counts := range []map[string]int{c.Before, c.After} {
		remaining := customMatchLimit
		for version, count := range counts {
			if version == "" || !utf8.ValidString(version) || count < 1 || count > remaining {
				return errors.New("invalid custom version distribution")
			}
			remaining -= count
		}
	}
	if maps.Equal(c.Before, c.After) {
		return errors.New("unchanged version distribution")
	}
	return nil
}

func customRecord(change CustomChange) (record, error) {
	if err := validateCustomChange(change); err != nil {
		return nil, err
	}
	return record{
		"packageFile": change.Path, "name": change.Name,
		"before": nonNilCounts(change.Before), "after": nonNilCounts(change.After),
	}, nil
}

func nonNilCounts(counts map[string]int) map[string]int {
	if counts == nil {
		return map[string]int{}
	}
	return counts
}

func readCustomRecord(item raw) (CustomChange, error) {
	if err := validateReplayJSON(item); err != nil {
		return CustomChange{}, errors.New("invalid custom record encoding")
	}
	return decodeValidatedCustomRecord(item)
}

// ReadV6 decodes records from its validated
// document here. Standalone inputs must go through readCustomRecord.
func decodeValidatedCustomRecord(item raw) (CustomChange, error) {
	var c CustomChange
	if err := decodeRecord(item, targets{
		"packageFile": &c.Path, "name": &c.Name, "before": &c.Before, "after": &c.After,
	}, nil); err != nil {
		return CustomChange{}, errors.New("invalid custom record fields")
	}
	if err := validateCustomChange(c); err != nil {
		return CustomChange{}, err
	}
	return c, nil
}

type customIdentities map[[2]string]bool

func (seen customIdentities) add(c CustomChange) error {
	key := [2]string{c.Name, c.Path}
	if seen[key] {
		return errors.New("duplicate manager and path")
	}
	seen[key] = true
	return nil
}

func customRecords(results *CustomResults) ([]record, error) {
	if results == nil {
		return nil, errors.New("missing custom results")
	}
	records := make([]record, 0, len(results.Changes))
	seen := make(customIdentities, len(results.Changes))
	for i, change := range results.Changes {
		item, err := customRecord(change)
		if err == nil {
			err = seen.add(change)
		}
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
	for i, item := range items {
		if err := validateReplayJSON(item); err != nil {
			return nil, fmt.Errorf("customChanges[%d]: invalid custom record encoding", i)
		}
	}
	return decodeValidatedCustomRecords(items)
}

// ReadV6 already checks every nested key and string in its input. Pass
// its validated array directly to this collection decoder.
func decodeValidatedCustomRecords(items []raw) (*CustomResults, error) {
	results := &CustomResults{Changes: make([]CustomChange, 0, len(items))}
	seen := make(customIdentities, len(items))
	for i, item := range items {
		change, err := decodeValidatedCustomRecord(item)
		if err == nil {
			err = seen.add(change)
		}
		if err != nil {
			return nil, fmt.Errorf("customChanges[%d]: %w", i, err)
		}
		results.Changes = append(results.Changes, change)
	}
	return results, nil
}
