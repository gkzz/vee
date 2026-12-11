package review

import (
	"testing"
	"time"
)

func TestClassifyVersionChange(t *testing.T) {
	tests := []struct {
		before, after                       string
		change, direction, kind, transition string
		v0                                  bool
	}{
		{before: "v1.9.0", after: "v2.0.0+incompatible", change: "major", direction: "upgrade", kind: "release"},
		{before: "v2.0.0+incompatible", after: "v1.9.0", change: "major", direction: "downgrade", kind: "release"},
		{before: "v1.9.0", after: "v1.10.0", change: "minor", direction: "upgrade", kind: "release"},
		{before: "v1.10.0", after: "v1.9.0", change: "minor", direction: "downgrade", kind: "release"},
		{before: "v1.2.9", after: "v1.2.10", change: "patch", direction: "upgrade", kind: "release"},
		{before: "v1.2.10", after: "v1.2.9", change: "patch", direction: "downgrade", kind: "release"},
		{before: "v1.2.0", after: "v1.3.0-rc.1", change: "minor", direction: "upgrade", kind: "pre-release"},
		{before: "v1.3.0-rc.1", after: "v1.3.0", change: "pre-release", direction: "upgrade", kind: "release", transition: "pre-release_to_release"},
		{before: "v1.3.0", after: "v1.3.0-rc.1", change: "pre-release", direction: "downgrade", kind: "pre-release", transition: "release_to_pre-release"},
		{before: "v1.3.0-rc.2", after: "v1.3.0-rc.10", change: "pre-release", direction: "upgrade", kind: "pre-release"},
		{before: "v0.1.0", after: "v0.2.0", change: "minor", direction: "upgrade", kind: "release", v0: true},
		{before: "v1.2.0", after: "v1.2.1-0.20261209120000-abcdef123456", change: "patch", direction: "upgrade", kind: "pseudo-version"},
		{before: "v1.2.1-0.20261209120000-abcdef123456", after: "v1.2.1-0.20261210120000-abcdef123457", change: "pseudo-version", direction: "upgrade", kind: "pseudo-version"},
		{before: "v2.0.0", after: "v2.0.0+incompatible", change: "unchanged", direction: "equal", kind: "release"},
		{after: "v1.0.0-rc.1", change: "added", kind: "pre-release"},
		{before: "v1.0.0", change: "removed"},
	}
	for _, test := range tests {
		t.Run(test.before+"→"+test.after, func(t *testing.T) {
			var got VersionReview
			classifyVersionChange(&got, test.before, test.after)
			if got.Change != test.change || got.Direction != test.direction || got.TargetKind != test.kind ||
				got.Transition != test.transition || got.TargetV0 != test.v0 {
				t.Fatalf("unexpected classification: %+v", got)
			}
		})
	}
}

func TestVersionAgeWholeDays(t *testing.T) {
	created := time.Date(2026, 12, 9, 15, 0, 0, 500, time.UTC)
	for _, test := range []struct {
		elapsed time.Duration
		want    int64
	}{
		{0, 0},
		{24*time.Hour - 1, 0},
		{24 * time.Hour, 1},
		{48 * time.Hour, 2},
	} {
		if got := wholeDays(created, created.Add(test.elapsed)); got != test.want {
			t.Errorf("wholeDays after %s = %d, want %d", test.elapsed, got, test.want)
		}
	}
}
