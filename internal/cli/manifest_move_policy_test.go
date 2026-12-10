package cli

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/review"
	"github.com/gkzz/vee/internal/staged"
)

func TestManifestMovePolicy(t *testing.T) {
	const old, next = "v1.0.0", "v1.1.0"
	for _, tc := range []struct {
		name, before, after, beforeEvidence, afterEvidence string
		status                                             int
		result, reason                                     string
		introduced, resolved                               string
	}{
		{"new advisory", old, next, "[]", `[{"id":"NEW"}]`, 4, "FAIL", "advisory_newly_reported", "NEW", ""},
		{"resolved advisory", old, next, `[{"id":"OLD"}]`, "[]", 0, "PASS", "no_new_advisory", "", "OLD"},
		{"missing baseline evidence", old, next, "", "[]", 3, "UNKNOWN", "observation_missing", "", ""},
		{"missing target evidence", old, next, "[]", "", 3, "UNKNOWN", "observation_missing", "", ""},
		{"added dependency", "", next, "", `[{"id":"NEW"}]`, 4, "FAIL", "advisory_newly_reported", "NEW", ""},
		{"removed dependency", old, "", "", "", 0, "PASS", "requirement_removed", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := testRepository(t)
			manifest := func(version string) string {
				raw := "module example.org/app\n"
				if version != "" {
					raw += "require example.org/lib " + version + "\n"
				}
				return raw
			}
			stageManifests(t, map[string]string{"old/go.mod": manifest(tc.before)})
			testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
			testGit(t, "rm", "old/go.mod")
			stageManifests(t, map[string]string{"new/go.mod": manifest(tc.after)})

			var targets []string
			for _, target := range []struct{ version, findings string }{{old, tc.beforeEvidence}, {next, tc.afterEvidence}} {
				if target.findings != "" {
					targets = append(targets, `{"module":"example.org/lib","version":"`+target.version+`","findings":`+target.findings+`}`)
				}
			}
			if len(targets) != 0 {
				writeFile(t, filepath.Join(repo, "evidence.json"), []byte(`{"schema":1,"source":"fixture","provider_version":"1","dataset":"fixture","dataset_updated_at":"2026-12-08T00:00:00Z","generated_at":"2026-12-08T00:00:00Z","targets":[`+strings.Join(targets, ",")+`]}`))
			}
			got, status := manifestJSON(t, repo)
			if status != tc.status || len(got.ManifestMoves) != 1 || len(got.Changes) != 1 {
				t.Fatalf("review = %+v, status %d", got, status)
			}
			item := got.Changes[0]
			if item.Path != "new/go.mod" || item.Before != tc.before || item.After != tc.after ||
				item.Result != tc.result || item.Reason != tc.reason {
				t.Fatalf("dependency change = %+v", item)
			}
			assertFinding := func(findings []evidence.Finding, want string) {
				t.Helper()
				if want == "" && len(findings) == 0 || want != "" && len(findings) == 1 && findings[0].ID == want {
					return
				}
				t.Errorf("findings = %+v, want %q", findings, want)
			}
			assertFinding(item.Introduced, tc.introduced)
			assertFinding(item.Resolved, tc.resolved)
		})
	}
}

func TestConcurrentManifestMoves(t *testing.T) {
	for _, tc := range []struct {
		name                            string
		before, after                   map[string]string
		moves                           []staged.ManifestMove
		duplicateBefore, duplicateAfter []string
	}{
		{
			name:   "independent moves",
			before: map[string]string{"one/go.mod": "example.org/one", "two/go.mod": "example.org/two"},
			after:  map[string]string{"new-one/go.mod": "example.org/one", "new-two/go.mod": "example.org/two"},
			moves: []staged.ManifestMove{
				{BeforePath: "one/go.mod", AfterPath: "new-one/go.mod", Module: "example.org/one", Basis: "module_declaration"},
				{BeforePath: "two/go.mod", AfterPath: "new-two/go.mod", Module: "example.org/two", Basis: "module_declaration"},
			},
		},
		{
			name:           "one to two",
			before:         map[string]string{"old/go.mod": "example.org/app"},
			after:          map[string]string{"new-a/go.mod": "example.org/app", "new-b/go.mod": "example.org/app"},
			duplicateAfter: []string{"new-a/go.mod", "new-b/go.mod"},
		},
		{
			name:            "two to one",
			before:          map[string]string{"old-a/go.mod": "example.org/app", "old-b/go.mod": "example.org/app"},
			after:           map[string]string{"new/go.mod": "example.org/app"},
			duplicateBefore: []string{"old-a/go.mod", "old-b/go.mod"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := testRepository(t)
			stage := func(paths map[string]string) {
				manifests := make(map[string]string)
				for name, module := range paths {
					manifests[name] = "module " + module + "\n"
				}
				stageManifests(t, manifests)
			}
			stage(tc.before)
			testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
			for name := range tc.before {
				testGit(t, "rm", "--", name)
			}
			stage(tc.after)
			got, status := manifestJSON(t, repo)
			if len(got.Changes) != 0 {
				t.Fatalf("unexpected dependency changes: %+v", got.Changes)
			}
			if tc.moves != nil {
				if status != 0 || !reflect.DeepEqual(got.ManifestMoves, tc.moves) || len(got.ManifestConflicts) != 0 {
					t.Fatalf("review = %+v, status %d", got, status)
				}
				return
			}
			if status != 3 || len(got.ManifestMoves) != 0 || len(got.ManifestConflicts) != 1 {
				t.Fatalf("review = %+v, status %d", got, status)
			}
			conflict := got.ManifestConflicts[0]
			want := []staged.ManifestCause{{Reason: "duplicate_module_identity", BeforePaths: tc.duplicateBefore, AfterPaths: tc.duplicateAfter}}
			if conflict.Module != "example.org/app" || !reflect.DeepEqual(conflict.Causes, want) {
				t.Fatalf("conflict = %+v, want causes %+v", conflict, want)
			}
		})
	}
}

func TestMoveDestinationObscuredByGitlink(t *testing.T) {
	repo := testRepository(t)
	head, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	stageManifests(t, map[string]string{"old/go.mod": "module example.org/app\n"})
	testGit(t, "update-index", "--add", "--cacheinfo", "160000,"+strings.TrimSpace(string(head))+",new")
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
	testGit(t, "rm", "--", "old/go.mod")
	testGit(t, "update-index", "--force-remove", "--", "new")
	stageManifests(t, map[string]string{"new/go.mod": "module example.org/app\n"})
	got, status := manifestJSON(t, repo)
	if status != 3 || len(got.ManifestMoves) != 0 || len(got.ManifestConflicts) != 1 ||
		!reflect.DeepEqual(got.ManifestConflicts[0].Causes, []staged.ManifestCause{{Reason: "manifest_absence_unverified", BeforePaths: []string{"new"}}}) {
		t.Fatalf("review = %+v, status %d", got, status)
	}
}

// TestMoveObscuredByRegularFile verifies that a tracked file at a manifest's
// parent path in the opposite snapshot blocks the move with exit status 3.
// The conflict reports the blocking path in HEAD for a blocked destination
// and in the index for a blocked source.
func TestMoveObscuredByRegularFile(t *testing.T) {
	for _, blockerInHead := range []bool{true, false} {
		name := "source blocked in index"
		if blockerInHead {
			name = "destination blocked in HEAD"
		}
		t.Run(name, func(t *testing.T) {
			repo := testRepository(t)
			const module = "module example.org/app\n"
			source, destination := "old/go.mod", "new/go.mod"
			blocker := "old"
			stage := map[string]string{source: module}
			if blockerInHead {
				blocker = "new"
				stage[blocker] = "tracked file\n"
			}
			stageManifests(t, stage)
			testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
			testGit(t, "rm", "--", source)
			stage = map[string]string{destination: module}
			if blockerInHead {
				testGit(t, "rm", "--", blocker)
			} else {
				stage[blocker] = "staged file\n"
			}
			stageManifests(t, stage)
			got, status := manifestJSON(t, repo)
			want := staged.ManifestCause{Reason: "manifest_absence_unverified"}
			if blockerInHead {
				want.BeforePaths = []string{blocker}
			} else {
				want.AfterPaths = []string{blocker}
			}
			if status != 3 || len(got.ManifestMoves) != 0 || len(got.ManifestConflicts) != 1 ||
				!reflect.DeepEqual(got.ManifestConflicts[0].Causes, []staged.ManifestCause{want}) {
				t.Fatalf("review = %+v, status %d; want conflict %+v", got, status, want)
			}
		})
	}
}

// TestIntentToAddRegularAncestorDoesNotBlockMove verifies that a move stays
// allowed after an intent-to-add entry is added at the source's parent path
// and an unrelated file is staged. The full report, including the staged
// snapshot fingerprint, must match the original review.
func TestIntentToAddRegularAncestorDoesNotBlockMove(t *testing.T) {
	repo := testRepository(t)
	const module = "module example.org/app\n"
	stageManifests(t, map[string]string{"old/go.mod": module})
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
	testGit(t, "rm", "--", "old/go.mod")
	stageManifests(t, map[string]string{"new/go.mod": module})
	before, status := manifestJSON(t, repo)
	if status != 0 || len(before.ManifestMoves) != 1 {
		t.Fatalf("review = %+v, status %d", before, status)
	}
	writeFile(t, "old", []byte("unstaged file\n"))
	testGit(t, "add", "-N", "--", "old")
	stageManifests(t, map[string]string{"unrelated.txt": "staged file\n"})

	after, status := manifestJSON(t, repo)
	if status != 0 || !reflect.DeepEqual(before, after) {
		t.Fatalf("before = %+v, after = %+v, status %d", before, after, status)
	}
}

func manifestJSON(t *testing.T, repo string) (review.Report, int) {
	t.Helper()
	out, status := runManifestReview(t, repo, "json")
	var got review.Report
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("decode review: %v, output %q", err, out)
	}
	return got, status
}
