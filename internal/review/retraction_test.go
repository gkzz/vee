package review

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/evidence"
)

func TestEvaluateRetractionIntervals(t *testing.T) {
	now := time.Now()
	record := evidence.RetractionRecord{
		Module: "example.org/lib", VersionList: []string{"v1.0.5", "v1.3.1", "v1.4.0-rc.1"},
		RetractionProvenance: evidence.RetractionProvenance{
			SourceVersion: "v1.3.1", Source: "fixture", ListSource: "fixture",
			StartedAt: now, ObservedAt: now, AcquiredAt: now,
		},
		GoMod: `module example.org/lib
retract v1.0.0 // Single version.
retract [v1.1.0, v1.2.0] // Inclusive interval.
retract (
	v1.3.0 // Unintended release.
	v1.3.1 // Self-retraction.
)
`,
	}
	observation, err := record.Validate(now)
	if err != nil {
		t.Fatal(err)
	}
	observations := map[string]evidence.RetractionObservation{record.Module: observation}
	for _, tc := range []struct{ version, result, rationale string }{
		{"v1.0.0", "RETRACTED", "Single version."},
		{"v1.1.0-rc.1", "NOT_RETRACTED", ""},
		{"v1.1.0", "RETRACTED", "Inclusive interval."},
		{"v1.1.1-0.20261211000000-012345abcdef", "RETRACTED", "Inclusive interval."},
		{"v1.2.0", "RETRACTED", "Inclusive interval."},
		{"v1.2.1", "NOT_RETRACTED", ""},
		{"v1.3.0", "RETRACTED", "Unintended release."},
		{"v1.3.1", "RETRACTED", "Self-retraction."},
		{"v2.0.0+incompatible", "UNKNOWN", ""},
		{"", "NOT APPLICABLE", ""},
	} {
		t.Run(tc.version, func(t *testing.T) {
			item := Change{Module: record.Module, After: tc.version}
			evaluateRetraction(&item, observations, now, false)
			if got := item.Retraction; got.Result != tc.result || got.Rationale != tc.rationale {
				t.Fatalf("retraction = %+v, want %s %q", got, tc.result, tc.rationale)
			}
		})
	}
}

func TestRetractionReasonSafeInTerminal(t *testing.T) {
	now := time.Now()
	record := evidence.RetractionRecord{
		Module: "example.org/lib", VersionList: []string{"v1.0.1"},
		RetractionProvenance: evidence.RetractionProvenance{
			SourceVersion: "v1.0.1", Source: "fixture", ListSource: "fixture",
			StartedAt: now, ObservedAt: now, AcquiredAt: now,
		},
		GoMod: "module example.org/lib\n// one\n// two \x1b[31m\u202e" + strings.Repeat("x", 900) + "\nretract v1.0.0\n",
	}
	observation, err := record.Validate(now)
	if err != nil {
		t.Fatal(err)
	}
	item := Change{Module: record.Module, After: "v1.0.0"}
	evaluateRetraction(&item, map[string]evidence.RetractionObservation{record.Module: observation}, now, false)
	var output bytes.Buffer
	printRetraction(&output, item.Retraction)
	if text := output.String(); strings.ContainsAny(text, "\x1b\u202e") ||
		!strings.Contains(text, "Retraction rationale: one two") || !strings.HasSuffix(item.Retraction.Rationale, "…") ||
		len([]rune(item.Retraction.Rationale)) != 257 {
		t.Fatalf("unsafe or unbounded output: %q", text)
	}
}
