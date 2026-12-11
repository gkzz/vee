package evidence

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

const InvalidVersionTimestamp = "version_created_at_invalid"

// time.Parse accepts some non-RFC 3339 spellings, including out-of-range offsets.
var versionTimestampPattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}[Tt][0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]+)?([Zz]|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$`)

type VersionObservation struct {
	Source           string     `json:"source"`
	AcquiredAt       time.Time  `json:"acquired_at"`
	VersionCreatedAt *time.Time `json:"version_created_at,omitempty"`
	TimestampIssue   string     `json:"timestamp_issue,omitempty"`
}

func (observation VersionObservation) CreationIssue() string {
	switch {
	case observation.TimestampIssue != "":
		return observation.TimestampIssue
	case observation.VersionCreatedAt == nil:
		return "version_created_at_missing"
	case observation.VersionCreatedAt.After(observation.AcquiredAt):
		return "version_created_at_future"
	default:
		return ""
	}
}

type VersionRecord struct {
	Module  string `json:"module"`
	Version string `json:"version"`
	VersionObservation
}

type versionMetadataFile struct {
	Schema  int             `json:"schema"`
	Modules []VersionRecord `json:"modules"`
}

type versionRecordInput struct {
	Module           string          `json:"module"`
	Version          string          `json:"version"`
	Source           string          `json:"source"`
	AcquiredAt       json.RawMessage `json:"acquired_at"`
	VersionCreatedAt json.RawMessage `json:"version_created_at"`
	TimestampIssue   string          `json:"timestamp_issue"`
}

func WriteVersionMetadata(ctx context.Context, file string, records []VersionRecord) error {
	if records == nil {
		records = []VersionRecord{}
	}
	data, err := json.MarshalIndent(versionMetadataFile{Schema: 1, Modules: records}, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(ctx, file, append(data, '\n'))
}

func ReadVersionMetadata(file string, now time.Time) (map[Coordinate]VersionObservation, error) {
	data, err := readLocalEvidence(file)
	if err != nil {
		return nil, err
	}
	var input struct {
		Schema  int                  `json:"schema"`
		Modules []versionRecordInput `json:"modules"`
	}
	if err := decodeEvidence(data, &input); err != nil {
		return nil, err
	}
	if input.Schema != 1 || input.Modules == nil {
		return nil, fmt.Errorf("invalid version evidence header")
	}
	observations := make(map[Coordinate]VersionObservation, len(input.Modules))
	for _, record := range input.Modules {
		key := Coordinate{record.Module, record.Version}
		if _, duplicate := observations[key]; duplicate {
			return nil, fmt.Errorf("duplicate version evidence for %q@%q", key.Module, key.Version)
		}
		observation, err := record.observation(now)
		if err != nil {
			return nil, fmt.Errorf("version evidence for %q@%q: %w", key.Module, key.Version, err)
		}
		observations[key] = observation
	}
	return observations, nil
}

func (record versionRecordInput) observation(now time.Time) (VersionObservation, error) {
	switch {
	case !Supported(record.Module, record.Version):
		return VersionObservation{}, fmt.Errorf("invalid module coordinate")
	case strings.TrimSpace(record.Source) == "":
		return VersionObservation{}, fmt.Errorf("missing source")
	case record.AcquiredAt == nil:
		return VersionObservation{}, fmt.Errorf("acquired_at is required")
	case record.TimestampIssue != "" && record.TimestampIssue != InvalidVersionTimestamp:
		return VersionObservation{}, fmt.Errorf("invalid timestamp_issue")
	}
	acquired, err := parseVersionTimestamp(record.AcquiredAt)
	if err != nil {
		return VersionObservation{}, fmt.Errorf("invalid acquired_at: %w", err)
	}
	if acquired.After(now) {
		return VersionObservation{}, fmt.Errorf("acquired_at is in the future")
	}
	observation := VersionObservation{Source: record.Source, AcquiredAt: acquired, TimestampIssue: record.TimestampIssue}
	if record.VersionCreatedAt != nil {
		if record.TimestampIssue != "" {
			return VersionObservation{}, fmt.Errorf("version_created_at and timestamp_issue cannot both be set")
		}
		created, err := parseVersionTimestamp(record.VersionCreatedAt)
		if err != nil {
			return VersionObservation{}, fmt.Errorf("invalid version_created_at: %w", err)
		}
		observation.VersionCreatedAt = &created
	}
	return observation, nil
}

// DecodeVersionInfo keeps the observation when only the optional timestamp is unusable.
func DecodeVersionInfo(key Coordinate, source string, body []byte, now time.Time) (VersionRecord, string, error) {
	info, err := readVersionInfoFields(body)
	if err != nil {
		return VersionRecord{}, "", fmt.Errorf("invalid version metadata object: %w", err)
	}
	var version string
	if err := json.Unmarshal(info["Version"], &version); err != nil || version == "" {
		return VersionRecord{}, "", fmt.Errorf("response Version is missing or invalid")
	}
	if version != key.Version {
		return VersionRecord{}, "", fmt.Errorf("response Version %q does not match requested version %q", version, key.Version)
	}

	record := VersionRecord{
		Module: key.Module, Version: key.Version,
		VersionObservation: VersionObservation{Source: source, AcquiredAt: now},
	}
	rawTime, present := info["Time"]
	if !present {
		return record, "", nil
	}
	created, err := parseVersionTimestamp(rawTime)
	if err != nil {
		record.TimestampIssue = InvalidVersionTimestamp
		return record, record.TimestampIssue, nil
	}
	if utc := created.UTC(); utc.Year() >= 0 && utc.Year() <= 9999 {
		created = utc
	}
	record.VersionCreatedAt = &created
	return record, record.CreationIssue(), nil
}

func readVersionInfoFields(body []byte) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	if token != json.Delim('{') {
		return nil, fmt.Errorf("expected a JSON object")
	}
	fields := make(map[string]json.RawMessage, 2)
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		name := token.(string)
		// Decode values as raw JSON so unused fields and an unusable Time
		// do not affect the validation of the object's Version.
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		switch name {
		case "Version", "Time":
			if _, exists := fields[name]; exists {
				return nil, fmt.Errorf("duplicate %q field", name)
			}
			fields[name] = value
		}
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("trailing version metadata data")
	}
	return fields, nil
}

func parseVersionTimestamp(rawTime json.RawMessage) (time.Time, error) {
	var value string
	if err := json.Unmarshal(rawTime, &value); err != nil {
		return time.Time{}, err
	}
	if !versionTimestampPattern.MatchString(value) {
		return time.Time{}, fmt.Errorf("expected an RFC 3339 timestamp")
	}
	parsed, err := time.Parse(time.RFC3339, strings.ToUpper(value))
	if err != nil {
		return time.Time{}, err
	}
	if parsed.IsZero() {
		return time.Time{}, fmt.Errorf("zero timestamp")
	}
	return parsed, nil
}
