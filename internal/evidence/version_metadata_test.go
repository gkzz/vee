package evidence

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDecodeVersionInfo(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	key := Coordinate{Module: "example.org/lib", Version: "v1.10.0"}
	const source = "https://proxy.golang.org/example.org/lib/@v/v1.10.0.info"
	for _, test := range []struct {
		name, body, issue, problem string
		hasTime                    bool
	}{
		{name: "valid", body: `{"Version":"v1.10.0","Time":"2026-12-09T13:00:00+01:00","Origin":{"Ref":"refs/tags/v1.10.0"}}`, hasTime: true},
		{name: "optional", body: `{"Version":"v1.10.0"}`},
		{name: "invalid syntax", body: `{"Version":"v1.10.0","Time":"2026-02-31T00:00:00Z"}`, issue: InvalidVersionTimestamp},
		{name: "timezone hour out of range", body: `{"Version":"v1.10.0","Time":"2026-12-09T12:00:00+24:00"}`, issue: InvalidVersionTimestamp},
		{name: "timezone minute out of range", body: `{"Version":"v1.10.0","Time":"2026-12-09T12:00:00+00:60"}`, issue: InvalidVersionTimestamp},
		{name: "escaped timezone", body: `{"Version":"v1.10.0","Time":"2026-12-09T12:00:00\u005a"}`, hasTime: true},
		{name: "invalid type", body: `{"Version":"v1.10.0","Time":123}`, issue: InvalidVersionTimestamp},
		{name: "out of range number", body: `{"Version":"v1.10.0","Time":1e400}`, issue: InvalidVersionTimestamp},
		{name: "out of range additional field", body: `{"Version":"v1.10.0","Time":"2026-12-09T12:00:00Z","Extra":1e400}`, hasTime: true},
		{name: "nested unknown fields with case variants", body: `{"Version":"v1.10.0","Time":"2026-12-09T12:00:00Z","Extra":{"label":1,"Label":2}}`, hasTime: true},
		{name: "nested invalid Time with case variants", body: `{"Version":"v1.10.0","Time":{"label":1,"Label":2}}`, issue: InvalidVersionTimestamp},
		{name: "future", body: `{"Version":"v1.10.0","Time":"2026-12-11T12:00:01Z"}`, hasTime: true, issue: "version_created_at_future"},
		{name: "mismatch", body: `{"Version":"v1.9.0"}`, problem: "does not match"},
		{name: "missing version", body: `{"Time":"2026-12-09T12:00:00Z"}`, problem: "missing or invalid"},
		{name: "ambiguous version", body: `{"Version":"v1.9.0","Version":"v1.10.0"}`, problem: "duplicate"},
		{name: "ambiguous Time", body: `{"Version":"v1.10.0","Time":"2026-12-09T12:00:00Z","Time":"2026-12-10T12:00:00Z"}`, problem: "duplicate"},
		{name: "invalid JSON", body: `{"Version":"v1.10.0"}{}`, problem: "invalid version metadata"},
	} {
		t.Run(test.name, func(t *testing.T) {
			record, issue, err := DecodeVersionInfo(key, source, []byte(test.body), now)
			if test.problem != "" {
				if err == nil || !strings.Contains(err.Error(), test.problem) {
					t.Fatalf("want error containing %q, got %v", test.problem, err)
				}
				return
			}
			if err != nil || issue != test.issue || record.Source != source || !record.AcquiredAt.Equal(now) ||
				record.Module != key.Module || record.Version != key.Version || (record.VersionCreatedAt != nil) != test.hasTime {
				t.Fatalf("unexpected observation: %+v, %q, %v", record, issue, err)
			}
			if test.issue == InvalidVersionTimestamp && (record.TimestampIssue != InvalidVersionTimestamp || record.VersionCreatedAt != nil) {
				t.Fatalf("invalid timestamp was not preserved as a diagnostic without a value: %+v", record)
			}
			if test.name == "valid" && record.VersionCreatedAt.Format(time.RFC3339) != "2026-12-09T12:00:00Z" {
				t.Errorf("unexpected creation time: %v", record.VersionCreatedAt)
			}
		})
	}
}

func TestReadVersionMetadataInvalidInput(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	const valid = `{"module":"example.org/lib","version":"v1.10.0","source":"fixture","acquired_at":"2026-12-11T11:00:00Z"}`
	for name, body := range map[string]string{
		"duplicate coordinate": valid + "," + valid,
		"unknown field":        strings.Replace(valid, "source", "unknown", 1),
		"missing source":       strings.Replace(valid, "fixture", " ", 1),
		"noncanonical version": strings.Replace(valid, "v1.10.0", "v1.10", 1),
		"future acquisition":   strings.Replace(valid, "11:00:00", "13:00:00", 1),
		"malformed creation":   strings.TrimSuffix(valid, "}") + `,"version_created_at":"invalid"}`,
		"invalid creation timezone": strings.TrimSuffix(valid, "}") +
			`,"version_created_at":"2026-12-09T12:00:00+24:00"}`,
		"invalid acquisition timezone": strings.Replace(valid, "2026-12-11T11:00:00Z", "2026-12-11T11:00:00+00:60", 1),
		"unknown issue":                strings.TrimSuffix(valid, "}") + `,"timestamp_issue":"unexpected"}`,
		"conflicting timestamp": strings.TrimSuffix(valid, "}") +
			`,"version_created_at":"2026-12-09T00:00:00Z","timestamp_issue":"version_created_at_invalid"}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "version.json")
			if err := os.WriteFile(path, []byte(`{"schema":1,"modules":[`+body+`]}`), 0600); err != nil {
				t.Fatal(err)
			}
			if got, err := ReadVersionMetadata(path, now); got != nil || err == nil {
				t.Fatalf("want rejected file, got %v, %v", got, err)
			}
		})
	}
}
