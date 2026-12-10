package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/review"
	"github.com/gkzz/vee/internal/staged"
)

func TestReviewManifestMoves(t *testing.T) {
	for _, tc := range []struct {
		name                                     string
		otherManifest                            string
		unknownIdentity                          bool
		unchangedDependencies                    bool
		projectGo                                string
		duplicate, hidden, nonregular, workspace bool
	}{
		{name: "pure move", unchangedDependencies: true, projectGo: "1.23.0"},
		{name: "move with project Go directive change", unchangedDependencies: true},
		{name: "pure move in workspace", unchangedDependencies: true, projectGo: "1.23.0", workspace: true},
		{name: "upgrade"},
		{name: "unrelated malformed requirement", otherManifest: "module example.org/other\nrequire malformed\n"},
		{name: "unrelated malformed requirement block", otherManifest: "require (\n malformed\n)\nmodule (\n require // module path\n)\n"},
		{name: "unrelated manifest with unknown identity", otherManifest: "module example.org/other\nmodule example.org/app\n", unknownIdentity: true},
		{name: "duplicate at unchanged path", duplicate: true},
		{name: "source hidden by staged symlink", hidden: true},
		{name: "source replaced by staged symlink", nonregular: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := testRepository(t)
			now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
			for _, dir := range []string{"old", "new", "other"} {
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
			}
			const app = "module example.org/app\n\ngo "
			const req = "\n\nrequire example.org/lib "
			writeFile(t, "old/go.mod", []byte(app+"1.23.0"+req+"v1.0.0\n"))
			otherManifest := tc.otherManifest
			if otherManifest == "" {
				otherManifest = "module example.org/other\n"
			}
			writeFile(t, "other/go.mod", []byte(otherManifest))
			if tc.duplicate {
				if err := os.Mkdir("duplicate", 0700); err != nil {
					t.Fatal(err)
				}
				writeFile(t, "duplicate/go.mod", []byte(app+"1.23.0\n"))
				testGit(t, "add", "duplicate/go.mod")
			}
			if tc.workspace {
				writeFile(t, "go.work", []byte("go 1.24.0\n\nuse ./old\n"))
				testGit(t, "add", "go.work")
			}
			testGit(t, "add", "old/go.mod", "other/go.mod")
			testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
			testGit(t, "rm", "old/go.mod")
			if tc.hidden {
				if err := os.Symlink("new", "old"); err != nil {
					t.Fatal(err)
				}
				testGit(t, "add", "old")
			}
			if tc.nonregular {
				if err := os.Mkdir("old", 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("../new/go.mod", "old/go.mod"); err != nil {
					t.Fatal(err)
				}
				testGit(t, "add", "old/go.mod")
			}
			next := "v1.1.0"
			if tc.unchangedDependencies {
				next = "v1.0.0"
			}
			projectGo := tc.projectGo
			if projectGo == "" {
				projectGo = "1.24.0"
			}
			writeFile(t, "new/go.mod", []byte(app+projectGo+req+next+"\n"))
			testGit(t, "add", "new/go.mod")
			if tc.unknownIdentity {
				if err := os.Mkdir("third", 0700); err != nil {
					t.Fatal(err)
				}
				writeFile(t, "third/go.mod", []byte("module example.org/third\n"+req+"v1.0.0\n"))
				testGit(t, "add", "third/go.mod")
			}
			if tc.duplicate {
				writeFile(t, "other/go.mod", []byte("module example.org/other\n\ngo 1.24.0"+req+"v1.0.0\n"))
				testGit(t, "add", "other/go.mod")
			}
			unstaged := []byte(app + "1.30.0" + req + "v1.9.0\n")
			writeFile(t, "new/go.mod", unstaged)
			read := func(name string) []byte {
				t.Helper()
				content, err := os.ReadFile(name)
				if err != nil {
					t.Fatal(err)
				}
				return content
			}
			index := read(filepath.Join(repo, ".git", "index"))
			vulnFile, goFile := filepath.Join(repo, "vuln.json"), filepath.Join(repo, "go.json")
			if !tc.unchangedDependencies {
				writeFile(t, vulnFile, []byte(`{"schema":1,"source":"fixture","provider_version":"1","dataset":"fixture","dataset_updated_at":"2026-12-08T00:00:00Z","generated_at":"2026-12-08T00:00:00Z","targets":[{"module":"example.org/lib","version":"v1.0.0","findings":[{"id":"EXAMPLE-1"}]},{"module":"example.org/lib","version":"v1.1.0","findings":[{"id":"EXAMPLE-1"}]}]}`))
				writeFile(t, goFile, []byte(`{"schema":1,"modules":[{"module":"example.org/lib","version":"v1.1.0","go_mod":"module example.org/lib\n\ngo 1.25.0\n","source":"fixture","acquired_at":"2026-12-08T00:00:00Z"}]}`))
			}
			args := []string{"review", "--staged", "--evidence", vulnFile, "--go-evidence", goFile}
			var stdout, stderr bytes.Buffer
			status := Run(context.Background(), append(args, "--format", "json"), &stdout, &stderr, now)
			var got review.Report
			if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
				t.Fatalf("decode JSON: %v, stdout %q, stderr %q", err, stdout.String(), stderr.String())
			}
			if !bytes.Equal(read("new/go.mod"), unstaged) ||
				!bytes.Equal(read(filepath.Join(repo, ".git", "index")), index) {
				t.Fatal("review modified the worktree or index")
			}
			if tc.workspace {
				if status != 3 || got.Decision != "BLOCK" || len(got.ManifestMoves) != 1 ||
					len(got.Changes) != 0 || len(got.Reasons) != 1 ||
					got.Reasons[0] != "unsupported_manifest_context: new/go.mod" {
					t.Fatalf("workspace review = %+v, status %d", got, status)
				}
				return
			}
			if tc.duplicate || tc.hidden || tc.nonregular || tc.unknownIdentity {
				if status != 3 || got.Decision != "BLOCK" || len(got.ManifestMoves) != 0 {
					t.Fatalf("review = %+v, status %d", got, status)
				}
				if tc.unknownIdentity {
					want := []staged.ManifestCause{{Reason: "unknown_module_identity", BeforePaths: []string{"other/go.mod"}, AfterPaths: []string{"other/go.mod"}}}
					if len(got.ManifestConflicts) != 1 || !reflect.DeepEqual(got.ManifestConflicts[0].Causes, want) {
						t.Fatalf("manifest conflicts = %+v, want causes %+v", got.ManifestConflicts, want)
					}
				}
				if tc.hidden || tc.nonregular {
					if len(got.Changes) != 2 {
						t.Fatalf("changes = %+v", got.Changes)
					}
					for _, item := range got.Changes {
						if item.Result != "UNKNOWN" || len(item.Introduced)+len(item.Resolved) != 0 ||
							len(item.BeforeFindings)+len(item.AfterFindings) != 1 {
							t.Fatalf("change involving symlink = %+v", item)
						}
					}
				}
				if tc.duplicate || tc.unknownIdentity {
					if len(got.Changes) != 3 {
						t.Fatalf("changes = %+v", got.Changes)
					}
					for _, item := range got.Changes {
						if item.Path == "other/go.mod" || item.Path == "third/go.mod" {
							if item.Result != "FAIL" || len(item.Introduced) != 1 {
								t.Fatalf("independent check = %+v", item)
							}
							continue
						}
						if item.Reason != "unsupported_manifest_correspondence" ||
							item.Result != "UNKNOWN" || len(item.Introduced)+len(item.Resolved) != 0 ||
							len(item.BeforeFindings)+len(item.AfterFindings) != 1 {
							t.Fatalf("ambiguous change = %+v", item)
						}
					}
				}
				return
			}
			if status != 0 || got.Decision != "ALLOW" || len(got.ManifestMoves) != 1 {
				t.Fatalf("review = %+v, status %d", got, status)
			}
			move := got.ManifestMoves[0]
			if move.BeforePath != "old/go.mod" || move.AfterPath != "new/go.mod" ||
				move.Module != "example.org/app" || move.Basis != "module_declaration" {
				t.Fatalf("move = %+v", move)
			}
			stdout.Reset()
			status = Run(context.Background(), append(args, "--format", "text"), &stdout, &stderr, now)
			if status != 0 || !strings.Contains(stdout.String(), `"old/go.mod" → "new/go.mod"`) {
				t.Fatalf("text report = %q, status %d, stderr %q", stdout.String(), status, stderr.String())
			}
			if tc.unchangedDependencies {
				if len(got.Changes) != 0 || got.Evidence != nil {
					t.Fatalf("move with unchanged dependencies triggered dependency checks: %+v", got)
				}
				return
			}
			if len(got.Changes) != 1 {
				t.Fatalf("changes = %+v", got.Changes)
			}
			item := got.Changes[0]
			if item.Path != "new/go.mod" || item.Before != "v1.0.0" || item.After != "v1.1.0" ||
				item.Result != "PASS" || item.GoRequirements.Project != "1.24.0" ||
				item.GoRequirements.Compatibility != "REVIEW REQUIRED" {
				t.Fatalf("move with upgrade = %+v, Go check = %+v", item, item.GoRequirements)
			}
		})
	}
}
