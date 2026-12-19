package cli

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"unicode/utf8"

	"github.com/gkzz/vee/internal/staged"
)

type diffReport struct {
	SchemaVersion int              `json:"schema_version"`
	Complete      bool             `json:"complete"`
	Changes       []diffChange     `json:"changes"`
	Diagnostics   []diffDiagnostic `json:"diagnostics"`
}

type diffChange struct {
	Ecosystem string   `json:"ecosystem"`
	Manifest  string   `json:"manifest"`
	Section   string   `json:"section,omitempty"`
	Name      string   `json:"name"`
	Before    *string  `json:"before"`
	After     *string  `json:"after"`
	Kind      diffKind `json:"kind"`
}

type diffDiagnostic struct {
	Manifest string `json:"manifest"`
	Code     string `json:"code"`
	Message  string `json:"message"`
}

func diffVersion(v string, missing bool) *string {
	if missing {
		return nil
	}
	return &v
}

func formatDiffJSON(changes staged.Changes) (string, error) {
	rows := diffRows(changes)
	report := diffReport{
		SchemaVersion: 1,
		Complete:      len(changes.ComparisonIssues) == 0,
		Changes:       make([]diffChange, 0, len(rows)),
		Diagnostics:   []diffDiagnostic{},
	}

	// encoding/json replaces invalid UTF-8, which can collapse distinct names.
	for _, row := range rows {
		if !utf8.ValidString(row.Path) {
			return "", fmt.Errorf("invalid UTF-8 in manifest path %q", row.Path)
		}
		if !utf8.ValidString(row.Module) {
			return "", fmt.Errorf("invalid UTF-8 in dependency name in %q", row.Path)
		}
		if !utf8.ValidString(row.Before) || !utf8.ValidString(row.After) {
			return "", fmt.Errorf("invalid UTF-8 in dependency version in %q", row.Path)
		}
		ecosystem := "go"
		if row.Section != "" {
			ecosystem = "npm"
		}
		report.Changes = append(report.Changes, diffChange{
			Ecosystem: ecosystem, Section: row.Section, Manifest: row.Path, Name: row.Module,
			Before: diffVersion(row.Before, row.BeforeMissing),
			After:  diffVersion(row.After, row.AfterMissing),
			Kind:   classifyDiff(row),
		})
	}
	for _, name := range slices.Sorted(maps.Keys(changes.ComparisonIssues)) {
		if !utf8.ValidString(name) {
			return "", fmt.Errorf("invalid UTF-8 in manifest path %q", name)
		}
		for _, issue := range changes.ComparisonIssues[name] {
			report.Diagnostics = append(report.Diagnostics, diffDiagnostic{Manifest: name, Code: issue.Code, Message: issue.Message})
		}
	}
	data, err := json.Marshal(report)
	return string(data) + "\n", err
}
