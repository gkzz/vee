package evidence

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/adapter/github"
)

func TestReadReleaseMappings(t *testing.T) {
	for _, test := range []struct {
		name, input string
		valid       bool
	}{
		{"explicit mapping", `{"schema":1,"mappings":[{"module":"google.golang.org/grpc","repository":"grpc/grpc-go","tag_prefix":""}]}`, true},
		{"subdirectory", `{"schema":1,"mappings":[{"module":"example.org/tools","repository":"owner/repo","tag_prefix":"tools/"}]}`, true},
		{"absolute URL", `{"schema":1,"mappings":[{"module":"example.org/tools","repository":"https://github.com/owner/repo","tag_prefix":""}]}`, false},
		{"missing prefix", `{"schema":1,"mappings":[{"module":"example.org/tools","repository":"owner/repo"}]}`, false},
		{"duplicate module", `{"schema":1,"mappings":[{"module":"example.org/tools","repository":"owner/repo","tag_prefix":""},{"module":"example.org/tools","repository":"owner/other","tag_prefix":""}]}`, false},
		{"extra key", `{"schema":1,"mappings":[],"allow_network":true}`, false},
		{"duplicate key", `{"schema":1,"schema":1,"mappings":[]}`, false},
		{"unsafe prefix", `{"schema":1,"mappings":[{"module":"example.org/tools","repository":"owner/repo","tag_prefix":"tools/\u001b"}]}`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "mapping.json")
			if err := os.WriteFile(path, []byte(test.input), 0600); err != nil {
				t.Fatal(err)
			}
			got, err := ReadReleaseMappings(path)
			if (err == nil) != test.valid || (test.valid && len(got) != 1) {
				t.Fatalf("ReadReleaseMappings = %+v, %v", got, err)
			}
		})
	}
}

func TestReleaseEvidenceValidation(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "release-notes.json")
	mappings := []ReleaseMapping{
		{Module: "example.org/one", Repository: "owner/repo", TagPrefix: "one/"},
		{Module: "example.org/missing"},
	}
	listings := []ReleaseListing{{
		Repository: "owner/repo", RepositoryID: 123, Provider: ReleaseProvider,
		Source: ReleaseSource("owner/repo"), AcquiredAt: now, PagesFetched: 1, Complete: true,
		Releases: []github.Release{{
			ID: 1, TagName: "one/v1.2.3", Name: "fixture", Body: "notes",
			PublishedAt: now.Add(-time.Hour), HTMLURL: "https://github.com/owner/repo/releases/tag/one/v1.2.3",
		}, {
			ID: 2, TagName: "one/v1.2.4-rc.1", Prerelease: true,
			PublishedAt: now, HTMLURL: "https://github.com/owner/repo/releases/tag/one/v1.2.4-rc.1",
		}},
	}}
	if err := WriteReleases(context.Background(), path, mappings, listings, now); err != nil {
		t.Fatal(err)
	}
	valid, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Repositories []struct {
			Releases []map[string]any
		}
	}
	if err := json.Unmarshal(valid, &saved); err != nil || len(saved.Repositories) != 1 || len(saved.Repositories[0].Releases) != 2 {
		t.Fatalf("expected two stored releases, got %s (error %v)", valid, err)
	}
	want := map[string]any{
		"id": float64(1), "tag_name": "one/v1.2.3", "name": "fixture", "body": "notes",
		"published_at": "2026-12-11T23:00:00Z", "draft": false, "prerelease": false,
		"html_url": "https://github.com/owner/repo/releases/tag/one/v1.2.3",
	}
	if got := saved.Repositories[0].Releases[0]; !maps.Equal(got, want) {
		t.Fatalf("stored release = %v, want %v", got, want)
	}
	if got := saved.Repositories[0].Releases[1]["prerelease"]; got != true {
		t.Fatalf("stored prerelease flag = %v, want true", got)
	}
	observations, err := ReadReleases(path, now)
	if err != nil || len(observations) != 2 || observations["example.org/one"].Listing == nil ||
		observations["example.org/missing"].Listing != nil {
		t.Fatalf("read round trip = %+v, %v", observations, err)
	}
	for _, tc := range []struct{ name, old, new string }{
		{"schema", `"schema":1`, `"schema":2`},
		{"mapping required prefix", `,"tag_prefix":"one/"`, ``},
		{"mapping identity", `"repository":"owner/repo","tag_prefix"`, `"repository":"owner/other","tag_prefix"`},
		{"untrusted source", `https://api.github.com/repos/`, `https://example.invalid/repos/`},
		{"invalid observed page count", `"pages_fetched":1`, `"pages_fetched":0`},
		{"inconsistent coverage", `"complete":true`, `"complete":true,"partial_reason":"page_limit"`},
		{"invalid partial reason", `"complete":true`, `"complete":false,"partial_reason":"arbitrary upstream error"`},
		{"missing repository ID", `"repository_id":123,`, ``},
		{"invalid ID", `"id":1`, `"id":-1`},
		{"future acquisition", `2026-12-12T00:00:00Z`, `2026-12-13T00:00:00Z`},
		{"future publication", `2026-12-11T23:00:00Z`, `2026-12-13T00:00:00Z`},
		{"draft", `"draft":false`, `"draft":true`},
		{"missing prerelease flag", `"prerelease":false,`, ``},
		{"null draft flag", `"draft":false`, `"draft":null`},
		{"arbitrary release link", `https://github.com/owner/repo/releases/`, `https://github.com/owner/other/releases/`},
		{"tag mismatch", `tag/one/v1.2.3`, `tag/one/v1.2.4`},
		{"unknown key", `"id":1`, `"id":1,"unexpected":null`},
		{"duplicate key", `"id":1`, `"id":1,"ID":2`},
		{"oversized release body", `"body":"notes"`, `"body":"` + strings.Repeat("x", github.MaxReleaseBodyBytes+1) + `"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(string(valid), tc.old) {
				t.Fatal("test input does not match")
			}
			modified := strings.Replace(string(valid), tc.old, tc.new, 1)
			if err := os.WriteFile(path, []byte(modified), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := ReadReleases(path, now); err == nil {
				t.Fatal("invalid evidence accepted")
			}
		})
	}
}
