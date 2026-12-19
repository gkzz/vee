package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"unicode/utf8"

	"github.com/gkzz/vee/internal/staged"
)

// diffReport is the shared input to the text renderer and JSON encoder.
type diffReport struct {
	SchemaVersion int              `json:"schemaVersion"`
	Complete      bool             `json:"complete"`
	Changes       []diffChange     `json:"changes"`
	Diagnostics   []diffDiagnostic `json:"diagnostics"`
}

type declaration struct {
	DepType string `json:"depType"`
	Value   string `json:"value"`
}

type diffChange struct {
	Manager       string         `json:"manager"`
	PackageFile   string         `json:"packageFile"`
	DepName       string         `json:"depName"`
	Before        *declaration   `json:"before"`
	After         *declaration   `json:"after"`
	ChangeType    changeType     `json:"changeType"`
	VersionChange *versionChange `json:"versionChange"`
}

type diffDiagnostic struct {
	PackageFile string `json:"packageFile"`
	Code        string `json:"code"`
	Message     string `json:"message"`
}

func (c diffChange) displayType() string {
	if c.After != nil {
		return c.After.DepType
	}
	return c.Before.DepType
}

func newDiffReport(changes staged.Changes) diffReport {
	report := diffReport{SchemaVersion: 1, Complete: len(changes.ComparisonIssues) == 0, Changes: make([]diffChange, 0, len(changes.Requirements)), Diagnostics: []diffDiagnostic{}}
	for _, row := range changes.Requirements {
		c := diffChange{Manager: row.Manager(), PackageFile: row.Path, DepName: row.Module}
		if row.BeforeType != "" {
			c.Before = &declaration{row.BeforeType, row.Before}
		}
		if row.AfterType != "" {
			c.After = &declaration{row.AfterType, row.After}
		}
		switch {
		case c.Before == nil:
			c.ChangeType = changeAdded
		case c.After == nil:
			c.ChangeType = changeRemoved
		default:
			c.ChangeType = changeModified
			direction := classifyVersionChange(row)
			c.VersionChange = &direction
		}
		report.Changes = append(report.Changes, c)
	}
	slices.SortFunc(report.Changes, func(a, b diffChange) int {
		if c := cmp.Compare(a.PackageFile, b.PackageFile); c != 0 {
			return c
		}
		if a.Manager == "npm" {
			if c := cmp.Compare(a.displayType(), b.displayType()); c != 0 {
				return c
			}
		}
		return cmp.Compare(a.DepName, b.DepName)
	})
	for _, name := range slices.Sorted(maps.Keys(changes.ComparisonIssues)) {
		for _, issue := range changes.ComparisonIssues[name] {
			report.Diagnostics = append(report.Diagnostics, diffDiagnostic{name, issue.Code, issue.Message})
		}
	}
	return report
}

func (report diffReport) validateEncoding() error {
	// encoding/json replaces invalid UTF-8, which can collapse distinct names.
	for _, row := range report.Changes {
		if !utf8.ValidString(row.PackageFile) {
			return fmt.Errorf("invalid UTF-8 in manifest path %q", row.PackageFile)
		}
		if !utf8.ValidString(row.DepName) {
			return fmt.Errorf("invalid UTF-8 in dependency name in %q", row.PackageFile)
		}
		for _, side := range []*declaration{row.Before, row.After} {
			if side != nil && !utf8.ValidString(side.Value) {
				return fmt.Errorf("invalid UTF-8 in dependency version in %q", row.PackageFile)
			}
		}
	}
	for _, issue := range report.Diagnostics {
		if !utf8.ValidString(issue.PackageFile) {
			return fmt.Errorf("invalid UTF-8 in manifest path %q", issue.PackageFile)
		}
	}
	return nil
}

func formatDiffJSON(report diffReport) (string, error) {
	data, err := json.Marshal(report)
	return string(data) + "\n", err
}
