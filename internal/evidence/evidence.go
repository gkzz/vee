// Package evidence reads, validates, and writes local evidence.
//
// See docs/specs/internal/evidence/README.md for the package specification.
package evidence

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"time"
	"unicode"

	"golang.org/x/mod/module"
)

type Finding struct {
	ID      string   `json:"id"`
	Aliases []string `json:"aliases,omitempty"`
	URL     string   `json:"url,omitempty"`
}

type Observation struct {
	Module    string    `json:"module"`
	Version   string    `json:"version"`
	Published bool      `json:"published,omitempty"`
	Findings  []Finding `json:"findings"`
}

type Provenance struct {
	Source           string     `json:"source"`
	ProviderVersion  string     `json:"provider_version,omitempty"`
	DatasetUpdatedAt *time.Time `json:"dataset_updated_at,omitempty"`
	Dataset          string     `json:"dataset"`
	GeneratedAt      time.Time  `json:"generated_at"`
}

type Snapshot struct {
	Schema int `json:"schema"`
	Provenance
	Targets []Observation `json:"targets"`
}

type Coordinate struct{ Module, Version string }

func Supported(path, version string) bool {
	return module.Check(path, version) == nil && module.CanonicalVersion(version) == version
}

func Read(path string) ([]byte, Snapshot, error) {
	var snapshot Snapshot
	data, err := readLocalEvidence(path)
	if err != nil {
		return nil, snapshot, err
	}
	if err := decodeEvidence(data, &snapshot); err != nil {
		return nil, snapshot, err
	}
	if snapshot.Schema != 1 || snapshot.Source == "" || snapshot.Dataset == "" || snapshot.GeneratedAt.IsZero() || snapshot.Targets == nil {
		return nil, snapshot, fmt.Errorf("invalid evidence header")
	}
	seen := make(map[Coordinate]bool)
	for _, target := range snapshot.Targets {
		key := Coordinate{target.Module, target.Version}
		if !Supported(key.Module, key.Version) || seen[key] || target.Findings == nil {
			return nil, snapshot, fmt.Errorf("invalid or duplicate observation for %s@%s", key.Module, key.Version)
		}
		seen[key] = true
		for _, advisory := range target.Findings {
			if advisory.ID == "" {
				return nil, snapshot, fmt.Errorf("missing advisory ID")
			}
			for _, alias := range advisory.Aliases {
				if alias == "" {
					return nil, snapshot, fmt.Errorf("empty advisory alias")
				}
			}
		}
	}
	return data, snapshot, nil
}

func (p Provenance) FreshnessIssue(now time.Time) string {
	const maxAge = 30 * 24 * time.Hour
	switch {
	case p.GeneratedAt.After(now):
		return "evidence_from_future"
	case now.Sub(p.GeneratedAt) > maxAge:
		return "evidence_stale"
	case p.DatasetUpdatedAt == nil || p.DatasetUpdatedAt.IsZero():
		return "dataset_freshness_unknown"
	case p.DatasetUpdatedAt.After(p.GeneratedAt):
		return "dataset_after_observation"
	case now.Sub(*p.DatasetUpdatedAt) > maxAge:
		return "dataset_stale"
	case strings.TrimSpace(p.ProviderVersion) == "":
		return "provider_version_unknown"
	default:
		return ""
	}
}

const maxLocalEvidenceBytes = 32 << 20

func readLocalEvidence(path string) ([]byte, error) {
	return readBoundedLocalEvidence(path, maxLocalEvidenceBytes)
}

func readBoundedLocalEvidence(path string, maxSize int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("evidence must be a regular file")
	}
	// Keep a swap between Lstat and open from following a symlink or blocking on a FIFO.
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err = file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxSize {
		return nil, fmt.Errorf("evidence must be a regular file of at most %d bytes", maxSize)
	}
	data, err := io.ReadAll(io.LimitReader(file, maxSize+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxSize {
		return nil, fmt.Errorf("evidence exceeds %d bytes", maxSize)
	}
	return data, nil
}

func decodeEvidence(data []byte, destination any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return fmt.Errorf("trailing evidence data")
	}
	if err := checkEvidenceKeys(json.NewDecoder(bytes.NewReader(data))); err != nil {
		return err
	}
	return nil
}

// checkEvidenceKeys walks one JSON value and tracks keys within each object.
func checkEvidenceKeys(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	switch token {
	case json.Delim('{'):
		keys := make(map[string]bool)
		for decoder.More() {
			token, err := decoder.Token()
			if err != nil {
				return err
			}
			key := token.(string)
			// encoding/json matches struct fields using Unicode simple case folding.
			folded := strings.Map(func(r rune) rune {
				for {
					next := unicode.SimpleFold(r)
					if next <= r {
						return next
					}
					r = next
				}
			}, key)
			// The smallest rune in the folding cycle identifies equivalent keys.
			if keys[folded] {
				return fmt.Errorf("duplicate evidence key %q", key)
			}
			keys[folded] = true
			if err := checkEvidenceKeys(decoder); err != nil {
				return err
			}
		}
	case json.Delim('['):
		for decoder.More() {
			if err := checkEvidenceKeys(decoder); err != nil {
				return err
			}
		}
	default:
		return nil
	}
	_, err = decoder.Token()
	return err
}

func ID(data []byte) string { return fmt.Sprintf("sha256:%x", sha256.Sum256(data)) }
