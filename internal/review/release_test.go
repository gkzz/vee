package review

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/adapter/github"
	"github.com/gkzz/vee/internal/evidence"
)

func TestEvaluateReleaseNotesRangeAndCoverage(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	item := Change{Module: "github.com/fsnotify/fsnotify", Before: "v1.6.0", After: "v1.8.0"}
	observation := evidence.ReleaseObservation{
		ReleaseMapping: evidence.ReleaseMapping{Module: item.Module, Repository: "fsnotify/fsnotify"},
		Listing: &evidence.ReleaseListing{
			Repository: "fsnotify/fsnotify", RepositoryID: 123, Provider: "github", Source: "https://api.github.com/repos/fsnotify/fsnotify/releases",
			AcquiredAt: now, PagesFetched: 2, Complete: true,
			Releases: []github.Release{
				{ID: 3, TagName: "v1.9.0", Name: "v1.9.0", Body: "outside upper bound", PublishedAt: now, HTMLURL: "https://github.com/fsnotify/fsnotify/releases/tag/v1.9.0"},
				{ID: 1, TagName: "v1.8.0", Name: "v1.8.0", Body: "target", PublishedAt: now, HTMLURL: "https://github.com/fsnotify/fsnotify/releases/tag/v1.8.0"},
				{ID: 2, TagName: "v1.7.0", Name: "v1.7.0", Body: "middle", PublishedAt: now, HTMLURL: "https://github.com/fsnotify/fsnotify/releases/tag/v1.7.0"},
				{ID: 8, TagName: "v1.7.0", Name: "duplicate", Body: "duplicate", PublishedAt: now, HTMLURL: "https://github.com/fsnotify/fsnotify/releases/tag/v1.7.0"},
				{ID: 4, TagName: "v1.6.0", Name: "v1.6.0", Body: "excluded baseline", PublishedAt: now, HTMLURL: "https://github.com/fsnotify/fsnotify/releases/tag/v1.6.0"},
				{ID: 5, TagName: "release-v1.7.0", Name: "wrong prefix", Body: "wrong prefix", PublishedAt: now},
				{ID: 6, TagName: "v1.7.1-rc.1", Name: "pre-release", Body: "excluded", Prerelease: true, PublishedAt: now},
				{ID: 7, TagName: "v1.7.2", Name: "draft", Body: "excluded", Draft: true, PublishedAt: now},
			},
		},
	}
	evaluateReleaseNotes(&item, map[string]evidence.ReleaseObservation{item.Module: observation}, false)

	got := item.ReleaseNotes
	if got.Coverage != "listing_complete_target_found" || len(got.Releases) != 2 || got.Releases[0].Version != "v1.7.0" || got.Releases[1].Version != "v1.8.0" || got.Releases[0].ID != 2 {
		t.Fatalf("unexpected release range result: %#v", got)
	}
}

func TestEvaluateReleaseNotesDistinguishesMissingAndPartialCoverage(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	base := Change{Module: "example.org/lib", Before: "v1.0.0", After: "v1.2.0"}
	tests := []struct {
		name         string
		observations map[string]evidence.ReleaseObservation
		want         string
	}{
		{name: "evidence missing", want: "evidence_missing"},
		{name: "mapping missing", observations: map[string]evidence.ReleaseObservation{base.Module: {ReleaseMapping: evidence.ReleaseMapping{Module: base.Module}}}, want: "repository_mapping_missing"},
		{name: "partial listing", observations: map[string]evidence.ReleaseObservation{base.Module: {
			ReleaseMapping: evidence.ReleaseMapping{Module: base.Module, Repository: "owner/lib", TagPrefix: "release-"},
			Listing:        &evidence.ReleaseListing{Repository: "owner/lib", AcquiredAt: now, PagesFetched: 5, PartialReason: "page_limit", Releases: []github.Release{{ID: 1, TagName: "release-v1.2.0", Name: "target", PublishedAt: now}}},
		}}, want: "partial_listing"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			item := base
			evaluateReleaseNotes(&item, test.observations, false)
			if item.ReleaseNotes.Coverage != test.want {
				t.Fatalf("coverage = %q, want %q", item.ReleaseNotes.Coverage, test.want)
			}
			if test.want == "partial_listing" && len(item.ReleaseNotes.Releases) != 1 {
				t.Fatalf("partial listing should show its known release: %#v", item.ReleaseNotes)
			}
		})
	}
}

func TestEvaluateReleaseNotesReportsMissingReleaseAndBody(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	item := Change{Module: "example.org/lib", Before: "v1.0.0", After: "v1.2.0"}
	observation := evidence.ReleaseObservation{
		ReleaseMapping: evidence.ReleaseMapping{Module: item.Module, Repository: "owner/lib"},
		Listing: &evidence.ReleaseListing{Repository: "owner/lib", AcquiredAt: now, PagesFetched: 1, Complete: true,
			Releases: []github.Release{{ID: 1, TagName: "v1.1.0", Name: "one release", PublishedAt: now}}},
	}
	evaluateReleaseNotes(&item, map[string]evidence.ReleaseObservation{item.Module: observation}, false)
	if item.ReleaseNotes.Coverage != "target_release_missing" || len(item.ReleaseNotes.Releases) != 1 || item.ReleaseNotes.Releases[0].BodyStatus != "release_body_missing" {
		t.Fatalf("unexpected missing release/body coverage: %#v", item.ReleaseNotes)
	}
}

func TestEvaluateReleaseNotesReportsEmptyCompleteRange(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	item := Change{Module: "example.org/lib", Before: "v1.0.0", After: "v1.2.0"}
	observation := evidence.ReleaseObservation{
		ReleaseMapping: evidence.ReleaseMapping{Module: item.Module, Repository: "owner/lib"},
		Listing:        &evidence.ReleaseListing{Repository: "owner/lib", AcquiredAt: now, PagesFetched: 1, Complete: true, Releases: []github.Release{}},
	}
	evaluateReleaseNotes(&item, map[string]evidence.ReleaseObservation{item.Module: observation}, false)
	if item.ReleaseNotes.Coverage != "no_release_in_range" || item.ReleaseNotes.Releases == nil || len(item.ReleaseNotes.Releases) != 0 {
		t.Fatalf("unexpected empty range result: %#v", item.ReleaseNotes)
	}
}

func TestReleaseNotesTerminalOutputSanitizesAndBoundsExternalText(t *testing.T) {
	body := strings.Repeat("a", 600) + "\x1b[31munsafe\x00"
	clean := safeReleaseText(body)
	if strings.ContainsAny(clean, "\x1b\x00\n\r") || len([]rune(clean)) > 501 || !strings.HasSuffix(clean, "…") {
		t.Fatalf("unsafe or unbounded terminal text: %q", clean)
	}
}

func TestPrintReleaseNotesIncludesStructuredJSONAndSafeTerminalBody(t *testing.T) {
	result := Report{
		Schema: 1, Decision: "ALLOW", EvaluatedAt: time.Now(),
		Changes: []Change{{Module: "example.org/lib", Before: "v1.0.0", After: "v1.1.0", ReleaseNotes: ReleaseNotesReview{
			Coverage: "listing_complete_target_found", Repository: "owner/lib", Complete: true, PagesFetched: 1,
			Releases: []ReleaseNote{{Version: "v1.1.0", Title: "v1.1.0", Body: "line one\nline two\x1b[31m", BodyStatus: "available", PublishedAt: time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC), URL: "https://github.com/owner/lib/releases/tag/v1.1.0"}},
		}}},
	}
	var jsonOutput bytes.Buffer
	if err := Print(&jsonOutput, "json", result); err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(jsonOutput.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	changes := decoded["changes"].([]any)
	releaseNotes := changes[0].(map[string]any)["release_notes"].(map[string]any)
	if releaseNotes["coverage"] != "listing_complete_target_found" || len(releaseNotes["releases"].([]any)) != 1 {
		t.Fatalf("JSON omitted structured release coverage: %s", jsonOutput.String())
	}
	if releaseNotes["complete"] != true {
		t.Fatalf("JSON omitted listing completion: %s", jsonOutput.String())
	}
	note := releaseNotes["releases"].([]any)[0].(map[string]any)
	if note["body_truncated"] != false {
		t.Fatalf("JSON omitted explicit body truncation state: %s", jsonOutput.String())
	}

	var terminal bytes.Buffer
	if err := Print(&terminal, "terminal", result); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(terminal.String(), "Release notes (GitHub listing complete; target release found) from owner/lib") ||
		!strings.Contains(terminal.String(), "line one line two") || strings.Contains(terminal.String(), "\x1b") {
		t.Fatalf("terminal output did not safely render release notes: %q", terminal.String())
	}
}

func TestReleaseBodyTruncationIsExplicitAfterSanitizing(t *testing.T) {
	for _, test := range []struct {
		name      string
		body      string
		wantLen   int
		truncated bool
	}{
		{name: "exact limit", body: strings.Repeat("a", 500), wantLen: 500},
		{name: "over limit", body: strings.Repeat("a", 501), wantLen: 501, truncated: true},
		{name: "empty", body: "", wantLen: 0},
		{name: "trailing whitespace and controls", body: strings.Repeat("a", 500) + " \x1b\n", wantLen: 500},
		{name: "controls do not count", body: strings.Repeat("a", 500) + "\x1b\x00", wantLen: 500},
		{name: "whitespace is normalized before measuring", body: strings.Repeat("a", 250) + strings.Repeat("\n", 1000) + strings.Repeat("b", 250), wantLen: 501, truncated: true},
		{name: "unicode rune count", body: strings.Repeat("界", 501), wantLen: 501, truncated: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := releaseNotesInRange("example.org/lib", "v1.0.0", "v1.1.0", "", []github.Release{{
				ID: 1, TagName: "v1.1.0", Name: "v1.1.0", Body: test.body,
				PublishedAt: time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC),
			}})
			if len(got) != 1 {
				t.Fatalf("release count = %d", len(got))
			}
			data, err := json.Marshal(got[0])
			if err != nil {
				t.Fatal(err)
			}
			var note map[string]any
			if err := json.Unmarshal(data, &note); err != nil {
				t.Fatal(err)
			}
			truncated, present := note["body_truncated"].(bool)
			if len([]rune(got[0].Body)) != test.wantLen || !present || truncated != test.truncated {
				t.Fatalf("body rune count = %d, truncated = %t / present %t, want %d / %t", len([]rune(got[0].Body)), truncated, present, test.wantLen, test.truncated)
			}
			if test.truncated && !strings.HasSuffix(got[0].Body, "…") {
				t.Fatalf("truncated body has no visible ellipsis: %q", got[0].Body)
			}
			if strings.ContainsAny(got[0].Body, "\x1b\x00\n") {
				t.Fatalf("body retains control characters: %q", got[0].Body)
			}
			var terminal strings.Builder
			printReleaseNotes(&terminal, ReleaseNotesReview{Releases: got})
			if marked := strings.Contains(terminal.String(), "Release body truncated after 500 characters"); marked != test.truncated {
				t.Fatalf("terminal marks truncation = %t, want %t", marked, test.truncated)
			}
		})
	}
}

func TestEvaluateReleaseNotesReportsUnsupportedUpgrades(t *testing.T) {
	for _, change := range []Change{
		{Before: "", After: "v1.1.0"},
		{Before: "v1.0.0", After: ""},
		{Before: "v1.1.0", After: "v1.0.0"},
		{Before: "v1.0.0-rc.1", After: "v1.1.0"},
		{Before: "v1.0.0", After: "v1.1.0-rc.1"},
		{Before: "v1.0.0", After: "v1.0.1-0.20261201000000-0123456789ab"},
		{Before: "v1.0.0", After: "v2.0.0+incompatible"},
		{Before: "v1.0.0", After: "v1.1.0", VersionMetadata: VersionReview{Reason: "unsupported_target"}},
	} {
		change.Module = "example.org/lib"
		evaluateReleaseNotes(&change, nil, false)
		if change.ReleaseNotes.Coverage != "unsupported_upgrade" || len(change.ReleaseNotes.Releases) != 0 {
			t.Errorf("%s -> %s: unexpected coverage %+v", change.Before, change.After, change.ReleaseNotes)
		}
	}
}
