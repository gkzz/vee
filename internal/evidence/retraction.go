package evidence

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

type RetractionProvenance struct {
	SourceVersion string    `json:"source_version"`
	ListSource    string    `json:"list_source"`
	Source        string    `json:"source"`
	StartedAt     time.Time `json:"started_at"`
	ObservedAt    time.Time `json:"observed_at"`
	AcquiredAt    time.Time `json:"acquired_at"`
}

type RetractionRecord struct {
	Module      string   `json:"module"`
	VersionList []string `json:"version_list"`
	GoMod       string   `json:"go_mod"`
	RetractionProvenance
}

type RetractionObservation struct {
	RetractionProvenance
	Directives []*modfile.Retract
}

type retractionFile struct {
	Schema  int                `json:"schema"`
	Modules []RetractionRecord `json:"modules"`
}

// SelectRetractionSource selects the latest supported tag before considering retractions.
func SelectRetractionSource(name string, versions []string) (string, error) {
	var release, prerelease string
	for _, version := range versions {
		if strings.HasSuffix(version, "+incompatible") {
			return "", fmt.Errorf("retraction source resolution with +incompatible is unsupported")
		}
		if !Supported(name, version) {
			return "", fmt.Errorf("invalid version in retraction source list")
		}
		if module.IsPseudoVersion(version) {
			continue
		}
		best := &release
		if semver.Prerelease(version) != "" {
			best = &prerelease
		}
		if semver.Compare(version, *best) > 0 {
			*best = version
		}
	}
	if release != "" {
		return release, nil
	}
	if prerelease != "" {
		return prerelease, nil
	}
	return "", fmt.Errorf("retraction source list contains no supported tags")
}

func (record RetractionRecord) Validate(now time.Time) (RetractionObservation, error) {
	if module.CheckPath(record.Module) != nil {
		return RetractionObservation{}, fmt.Errorf("invalid module path")
	}
	if strings.TrimSpace(record.ListSource) == "" || strings.TrimSpace(record.Source) == "" {
		return RetractionObservation{}, fmt.Errorf("missing retraction evidence provenance")
	}
	for _, timestamp := range []time.Time{record.StartedAt, record.ObservedAt, record.AcquiredAt} {
		if _, err := timestamp.MarshalJSON(); timestamp.IsZero() || err != nil {
			return RetractionObservation{}, fmt.Errorf("invalid retraction evidence timestamps")
		}
	}
	if record.ObservedAt.Before(record.StartedAt) || record.AcquiredAt.Before(record.ObservedAt) || record.AcquiredAt.After(now) {
		return RetractionObservation{}, fmt.Errorf("invalid retraction evidence timestamps")
	}
	source, err := SelectRetractionSource(record.Module, record.VersionList)
	if err != nil {
		return RetractionObservation{}, err
	}
	if source != record.SourceVersion {
		return RetractionObservation{}, fmt.Errorf("source_version does not match selected tag")
	}
	if !utf8.ValidString(record.GoMod) {
		return RetractionObservation{}, fmt.Errorf("retraction source manifest is not valid UTF-8")
	}
	manifest, err := modfile.Parse("go.mod", []byte(record.GoMod), nil)
	if err != nil {
		return RetractionObservation{}, fmt.Errorf("invalid retraction source manifest")
	}
	if manifest.Module == nil || manifest.Module.Mod.Path != record.Module {
		return RetractionObservation{}, fmt.Errorf("retraction source module directive does not match")
	}
	for _, directive := range manifest.Retract {
		low, high := directive.Low, directive.High
		if low == "" || high == "" || module.CanonicalVersion(low) != low || module.CanonicalVersion(high) != high {
			return RetractionObservation{}, fmt.Errorf("invalid retraction interval version")
		}
		if semver.Compare(low, high) > 0 {
			return RetractionObservation{}, fmt.Errorf("reversed retraction interval")
		}
	}
	return RetractionObservation{RetractionProvenance: record.RetractionProvenance, Directives: manifest.Retract}, nil
}

func WriteRetractions(ctx context.Context, file string, records []RetractionRecord) error {
	if records == nil {
		records = []RetractionRecord{}
	}
	data, err := json.MarshalIndent(retractionFile{Schema: 1, Modules: records}, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(ctx, file, append(data, '\n'))
}

func ReadRetractions(file string, now time.Time) (map[string]RetractionObservation, error) {
	data, err := readLocalEvidence(file)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("retraction evidence is not valid UTF-8")
	}
	var input retractionFile
	if err := decodeEvidence(data, &input); err != nil {
		return nil, err
	}
	if input.Schema != 1 || input.Modules == nil {
		return nil, fmt.Errorf("invalid retraction evidence header")
	}
	observations := make(map[string]RetractionObservation, len(input.Modules))
	for _, record := range input.Modules {
		if _, duplicate := observations[record.Module]; duplicate {
			return nil, fmt.Errorf("duplicate retraction evidence for %q", record.Module)
		}
		observation, err := record.Validate(now)
		if err != nil {
			return nil, fmt.Errorf("retraction evidence for %q: %w", record.Module, err)
		}
		observations[record.Module] = observation
	}
	return observations, nil
}
