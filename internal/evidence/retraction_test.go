package evidence

import (
	"strings"
	"testing"
	"time"
)

func TestSelectRetractionSource(t *testing.T) {
	const name = "example.org/lib"
	for _, tc := range []struct {
		name     string
		versions []string
		want     string
	}{
		{"unsorted duplicates", []string{"v1.1.0", "v1.0.0", "v1.1.0"}, "v1.1.0"},
		{"release before later prerelease", []string{"v1.1.0-rc.1", "v1.0.0"}, "v1.0.0"},
		{"prereleases only", []string{"v1.1.0-rc.2", "v1.1.0-rc.1"}, "v1.1.0-rc.2"},
		{"skip pseudoversion", []string{"v1.1.0-0.20261211000000-012345abcdef", "v1.1.0-rc.1"}, "v1.1.0-rc.1"},
		{"no tags", []string{"v0.0.0-20261211000000-012345abcdef"}, ""},
		{"empty", nil, ""},
		{"incompatible", []string{"v1.0.0", "v2.0.0+incompatible"}, ""},
		{"invalid", []string{"v1.0.0", "v1.1"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := SelectRetractionSource(name, tc.versions)
			if got != tc.want || (err != nil) != (tc.want == "") {
				t.Fatalf("source = %q, error = %v, want %q", got, err, tc.want)
			}
		})
	}
}

func TestValidateRetractionRecord(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		name   string
		update func(*RetractionRecord)
		want   string
	}{
		{"valid", func(*RetractionRecord) {}, ""},
		{"wrong source", func(r *RetractionRecord) { r.SourceVersion = "v1.0.0" }, "source_version"},
		{"wrong module", func(r *RetractionRecord) { r.GoMod = "module example.org/other\n" }, "module directive"},
		{"invalid interval syntax", func(r *RetractionRecord) { r.GoMod += "retract [v1.0.0, v1.0.1\n" }, "invalid retraction source manifest"},
		{"invalid bound", func(r *RetractionRecord) { r.GoMod += "retract nope\n" }, "invalid retraction interval version"},
		{"reversed interval", func(r *RetractionRecord) { r.GoMod += "retract [v1.1.0, v1.0.0]\n" }, "reversed retraction interval"},
		{"future timestamp", func(r *RetractionRecord) { r.AcquiredAt = now.Add(time.Second) }, "timestamps"},
		{"wrong timestamp order", func(r *RetractionRecord) { r.ObservedAt = now.Add(-time.Second) }, "timestamps"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := RetractionRecord{
				Module: "example.org/lib", VersionList: []string{"v1.0.1", "v1.0.0"},
				GoMod: "module example.org/lib\n",
				RetractionProvenance: RetractionProvenance{
					SourceVersion: "v1.0.1", Source: "fixture", ListSource: "fixture",
					StartedAt: now, ObservedAt: now, AcquiredAt: now,
				},
			}
			tc.update(&record)
			_, err := record.Validate(now)
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("validation error = %v, want %q", err, tc.want)
			}
		})
	}
}
