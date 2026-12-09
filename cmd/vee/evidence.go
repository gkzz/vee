package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"

	"golang.org/x/mod/module"
)

type finding struct {
	ID      string   `json:"id"`
	Aliases []string `json:"aliases,omitempty"`
	URL     string   `json:"url,omitempty"`
}

type observation struct {
	Module    string    `json:"module"`
	Version   string    `json:"version"`
	Published bool      `json:"published,omitempty"`
	Findings  []finding `json:"findings"`
}

type provenance struct {
	Source           string     `json:"source"`
	ProviderVersion  string     `json:"provider_version,omitempty"`
	DatasetUpdatedAt *time.Time `json:"dataset_updated_at,omitempty"`
	Dataset          string     `json:"dataset"`
	GeneratedAt      time.Time  `json:"generated_at"`
}

func (p provenance) freshnessIssue(now time.Time) string {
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

type evidence struct {
	Schema int `json:"schema"`
	provenance
	Targets []observation `json:"targets"`
}

type coordinate struct{ module, version string }

func supported(path, version string) bool {
	return module.Check(path, version) == nil && module.CanonicalVersion(version) == version
}

func readLocalEvidence(path string) ([]byte, error) {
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
	const maxSize = 32 << 20
	if !info.Mode().IsRegular() || info.Size() > maxSize {
		return nil, fmt.Errorf("evidence must be a regular file of at most %d bytes", maxSize)
	}
	data, err := io.ReadAll(io.LimitReader(file, maxSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxSize {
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

func readEvidence(path string) ([]byte, evidence, error) {
	var snapshot evidence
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
	seen := make(map[coordinate]bool)
	for _, target := range snapshot.Targets {
		key := coordinate{target.Module, target.Version}
		if !supported(key.module, key.version) || seen[key] || target.Findings == nil {
			return nil, snapshot, fmt.Errorf("invalid or duplicate observation for %s@%s", key.module, key.version)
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

func installEvidence(ctx context.Context, source, destination string, now time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data, snapshot, err := readEvidence(source)
	if err != nil {
		return err
	}
	if issue := snapshot.freshnessIssue(now); issue != "" {
		return fmt.Errorf("%s: %q", issue, source)
	}
	dir := filepath.Dir(destination)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	lockPath := destination + ".lock"
	lock, err := os.OpenFile(lockPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("lock evidence destination: %w", err)
	}
	defer os.Remove(lockPath)
	if err := lock.Close(); err != nil {
		return err
	}

	_, installed, err := readEvidence(destination)
	switch {
	case err == nil && installed.Source == snapshot.Source:
		olderDataset := installed.DatasetUpdatedAt != nil && snapshot.DatasetUpdatedAt.Before(*installed.DatasetUpdatedAt)
		if snapshot.GeneratedAt.Before(installed.GeneratedAt) || olderDataset {
			return fmt.Errorf("evidence_downgrade: %q is older than %q", source, destination)
		}
	case err != nil && !errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("read installed evidence: %w", err)
	}

	temp, err := os.CreateTemp(dir, ".vee-evidence-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	if _, err := temp.Write(data); err != nil {
		return err
	}
	if err := temp.Sync(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), destination)
}

func evidenceID(data []byte) string { return fmt.Sprintf("sha256:%x", sha256.Sum256(data)) }
