// Package report defines the shared dependency report and its output formats.
//
// See docs/specs/internal/report/README.md for the package specification.
package report

import (
	"encoding/json"
	"fmt"
	"unicode/utf8"
)

type Scope struct {
	MiseTaskTools  bool   `json:"miseTaskTools"`
	MiseMinVersion bool   `json:"miseMinVersion"`
	MiseLock       string `json:"miseLock"`
}

// Report is the shared input to the text renderer and JSON encoder.
type Report struct {
	Custom        *CustomResults `json:"-"`
	Replay        *ReplayScope   `json:"-"`
	Scope         *Scope         `json:"scope,omitempty"`
	SchemaVersion int            `json:"schemaVersion"`
	Complete      bool           `json:"complete"`
	Changes       []Change       `json:"changes"`
	Diagnostics   []Diagnostic   `json:"diagnostics"`
	MiseLock      *MiseLock      `json:"miseLock,omitempty"`
	MisePairs     []MisePair     `json:"misePairs,omitzero"`
	MiseLockDirs  []string       `json:"miseLockDirs,omitzero"`
}

type Declaration struct {
	DepType string `json:"depType"`
	Value   string `json:"value"`
}

type Change struct {
	Check, JobID, Stage     string          `json:"-"`
	BeforeImage, AfterImage *ImageReference `json:"-"`
	Task                    *string         `json:"task,omitempty"`
	Manager                 string          `json:"manager"`
	PackageFile             string          `json:"packageFile"`
	DepName                 string          `json:"depName"`
	Before                  *Declaration    `json:"before"`
	After                   *Declaration    `json:"after"`
	ChangeType              ChangeType      `json:"changeType"`
	VersionChange           *VersionChange  `json:"versionChange"`
}

type Diagnostic struct {
	Context     *DiagnosticContext `json:"-"`
	PackageFile string             `json:"packageFile"`
	Code        string             `json:"code"`
	Message     string             `json:"message"`
}

func (c Change) DisplayType() string {
	if c.After != nil {
		return c.After.DepType
	}
	return c.Before.DepType
}

type ChangeType string

const (
	ChangeAdded    ChangeType = "added"
	ChangeRemoved  ChangeType = "removed"
	ChangeModified ChangeType = "modified"
)

type VersionChange string

const (
	VersionUpgrade         VersionChange = "upgrade"
	VersionDowngrade       VersionChange = "downgrade"
	VersionEqualPrecedence VersionChange = "equalPrecedence"
	VersionUnchanged       VersionChange = "unchanged"
	VersionUnknown         VersionChange = "unknown"
)

// ValidateEncoding checks manifest paths, dependency names and version values
// for invalid UTF-8. For v5 it also checks the replay size before either
// output format expands repeated task names.
func (report Report) ValidateEncoding() error {
	for _, row := range report.Changes {
		if !utf8.ValidString(row.PackageFile) {
			return fmt.Errorf("invalid UTF-8 in manifest path %q", row.PackageFile)
		}
		if row.Task != nil && !utf8.ValidString(*row.Task) {
			return fmt.Errorf("invalid UTF-8 in task name in %q", row.PackageFile)
		}
		if !utf8.ValidString(row.DepName) {
			return fmt.Errorf("invalid UTF-8 in dependency name in %q", row.PackageFile)
		}
		for _, side := range []*Declaration{row.Before, row.After} {
			if side != nil && !utf8.ValidString(side.Value) {
				return fmt.Errorf("invalid UTF-8 in dependency version in %q", row.PackageFile)
			}
		}
	}
	if report.MiseLock != nil {
		for _, u := range report.MiseLock.Updates {
			for _, value := range []string{u.Name, u.RequestedBefore, u.RequestedAfter, u.LockedBefore, u.LockedAfter} {
				if !utf8.ValidString(value) {
					return fmt.Errorf("invalid UTF-8 in mise tool update")
				}
			}
		}
	}
	for _, pair := range report.MisePairs {
		if !utf8.ValidString(pair.LockPath) {
			return fmt.Errorf("invalid UTF-8 in mise lock path")
		}
		for _, path := range pair.ConfigPaths {
			if !utf8.ValidString(path) {
				return fmt.Errorf("invalid UTF-8 in mise configuration path")
			}
		}
		for _, u := range pair.Updates {
			for _, value := range []string{u.Name, u.Requested.Before, u.Requested.After, u.Locked.Before, u.Locked.After} {
				if !utf8.ValidString(value) {
					return fmt.Errorf("invalid UTF-8 in mise tool update")
				}
			}
		}
	}
	for _, path := range report.MiseLockDirs {
		if !utf8.ValidString(path) {
			return fmt.Errorf("invalid UTF-8 in mise lock directory")
		}
	}
	for _, issue := range report.Diagnostics {
		if !utf8.ValidString(issue.PackageFile) {
			return fmt.Errorf("invalid UTF-8 in manifest path %q", issue.PackageFile)
		}
	}
	if report.SchemaVersion == 5 {
		return report.checkReplaySize(ReplayLimit)
	}
	return nil
}

// ReplayLimit is the maximum number of bytes vee show accepts.
const ReplayLimit = 32 << 20

type byteBudget int

func (remaining *byteBudget) Write(p []byte) (int, error) {
	if len(p) > int(*remaining) {
		return 0, fmt.Errorf("JSON v5 report exceeds the %d MiB replay limit", ReplayLimit>>20)
	}
	*remaining -= byteBudget(len(p))
	return len(p), nil
}

// Encode one row at a time so an oversized report never has to be built
// in memory. The envelope includes the array brackets and final newline.
// Each row's newline stands in for a comma, except on the first row.
func (r Report) checkReplaySize(limit int) error {
	changes, diagnostics := r.Changes, r.Diagnostics
	r.Changes, r.Diagnostics = changes[:0], diagnostics[:0]
	remaining := byteBudget(limit)
	enc := json.NewEncoder(&remaining)
	if err := enc.Encode(r); err != nil {
		return err
	}
	for i := range changes {
		if i == 0 {
			remaining++
		}
		if err := enc.Encode(&changes[i]); err != nil {
			return err
		}
	}
	for i := range diagnostics {
		if i == 0 {
			remaining++
		}
		if err := enc.Encode(&diagnostics[i]); err != nil {
			return err
		}
	}
	return nil
}

// JSON encodes the report with a trailing newline. Call [Report.ValidateEncoding]
// first because encoding/json silently replaces invalid UTF-8 with U+FFFD.
func (report Report) JSON() (string, error) {
	if report.Custom != nil {
		return "", ErrCustomJSON
	}
	if report.Replay != nil {
		return "", fmt.Errorf("v6 replay cannot be encoded by the legacy writer")
	}
	if (report.SchemaVersion == 3 || report.SchemaVersion == 4) && report.MisePairs == nil {
		report.MisePairs = []MisePair{}
	}
	if report.SchemaVersion == 4 && report.MiseLockDirs == nil {
		report.MiseLockDirs = []string{}
	}
	data, err := json.Marshal(report)
	return string(data) + "\n", err
}
