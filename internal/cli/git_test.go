package cli

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/review"
)

func TestRepositoryPreservesExternalGitConfig(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*testing.T) string
	}{
		{"update", testRepository},
		{"addition", testAddedRepository},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := filepath.Join(t.TempDir(), "external.gitconfig")
			const original = "[user]\n\tname = Original\n\temail = original@example.invalid\n"
			writeFile(t, config, []byte(original))
			// Supply a valid identity even if Git redirects config writes outside the fixture.
			t.Setenv("GIT_CONFIG_GLOBAL", config)
			t.Setenv("GIT_CONFIG", config)
			tc.setup(t)
			got, err := os.ReadFile(config)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != original {
				t.Fatal("repository setup changed the external Git configuration")
			}
		})
	}
}

func TestReviewAlternateIndex(t *testing.T) {
	repo := testRepository(t)
	now := time.Now()
	normal := reviewOutput(t, now, 3)
	if len(normal.Changes) != 1 || normal.Changes[0].After != "v1.1.0" {
		t.Fatalf("default index reviewed unexpected changes: %+v", normal.Changes)
	}

	alternate := filepath.Join(repo, "alternate.index")
	t.Setenv("GIT_INDEX_FILE", alternate)
	testGit(t, "read-tree", "HEAD")
	writeFile(t, "go.mod", []byte("module example.org/project\n\ngo 1.27\n\nrequire example.org/lib v1.2.0\n"))
	testGit(t, "add", "go.mod")

	nested := filepath.Join(repo, "nested")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	// A valid index at the same relative path under nested must never be used.
	decoy, err := os.ReadFile(filepath.Join(repo, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(nested, "alternate.index"), decoy)
	want := reviewOutput(t, now, 3)
	if want.Index == normal.Index || len(want.Changes) != 1 || want.Changes[0].After != "v1.2.0" {
		t.Fatalf("absolute alternate index reviewed unexpected changes: %+v", want)
	}
	t.Setenv("GIT_INDEX_FILE", "alternate.index")
	root := reviewOutput(t, now, 3)
	t.Chdir(nested)
	relative := reviewOutput(t, now, 3)
	for _, result := range []review.Report{root, relative} {
		if result.Index != want.Index || len(result.Changes) != 1 || result.Changes[0].After != "v1.2.0" {
			t.Errorf("relative alternate index differs from absolute index: %+v", result)
		}
	}
}

func TestReviewDetectsAlternateIndexChange(t *testing.T) {
	repo := testRepository(t)
	defaultIndex, err := os.ReadFile(filepath.Join(repo, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, "alternate.index", defaultIndex)
	replacement := filepath.Join(repo, "replacement.index")
	t.Setenv("GIT_INDEX_FILE", replacement)
	testGit(t, "read-tree", "HEAD")

	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	root, err := exec.Command(realGit, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("VEE_TEST_REAL_GIT", realGit)
	t.Setenv("VEE_TEST_REPLACEMENT_INDEX", replacement)
	t.Setenv("VEE_TEST_ALTERNATE_INDEX", filepath.Join(strings.TrimSuffix(string(root), "\n"), "alternate.index"))
	unexpectedIndex := filepath.Join(repo, "unexpected-index")
	t.Setenv("VEE_TEST_UNEXPECTED_INDEX", unexpectedIndex)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(`#!/bin/sh
for arg do
    case "$arg" in
        ls-files|diff|cat-file)
            if [ "$GIT_INDEX_FILE" != "$VEE_TEST_ALTERNATE_INDEX" ]; then
                printf '%s: %s\n' "$arg" "$GIT_INDEX_FILE" >> "$VEE_TEST_UNEXPECTED_INDEX"
            fi
            ;;
    esac
    if [ "$arg" = "cat-file" ] && [ -f "$VEE_TEST_REPLACEMENT_INDEX" ]; then
        mv "$VEE_TEST_REPLACEMENT_INDEX" "$VEE_TEST_ALTERNATE_INDEX" || exit 1
        break
    fi
done
exec "$VEE_TEST_REAL_GIT" "$@"
`), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GIT_INDEX_FILE", "alternate.index")
	nested := filepath.Join(repo, "nested")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(nested)

	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	writeOfflineObservations(t, now,
		evidence.Observation{Module: "example.org/lib", Version: "v1.0.0", Findings: []evidence.Finding{}},
		evidence.Observation{Module: "example.org/lib", Version: "v1.1.0", Findings: []evidence.Finding{{ID: "NEW"}}},
	)
	result := reviewOutput(t, now, 1)
	zero := 0
	want := []review.BlockingReason{{Code: "advisory_newly_reported", ChangeIndex: &zero}}
	if !reflect.DeepEqual(result.BlockingReasons, want) {
		t.Fatalf("expected only the original advisory in blocking_reasons: %+v", result)
	}
	if result.Decision != "BLOCK" || !slices.Contains(result.Reasons, "snapshot_changed_during_review") {
		t.Fatalf("index change was not reported: %+v", result)
	}
	if data, err := os.ReadFile(unexpectedIndex); !os.IsNotExist(err) {
		t.Fatalf("Git operations did not use the fixed index: %s (%v)", data, err)
	}
}

func TestReviewRevalidationScope(t *testing.T) {
	tests := []struct {
		name       string
		kind       string
		wantStatus int
	}{
		{name: "unrelated regular file", kind: "regular", wantStatus: 0},
		{name: "unrelated symlink", kind: "symlink", wantStatus: 0},
		{name: "unrelated gitlink", kind: "gitlink", wantStatus: 0},
		{name: "go.mod changes during review", kind: "go-mod", wantStatus: 1},
		{name: "go.work is added during review", kind: "go-work", wantStatus: 1},
		{name: "manifest ancestor becomes symlink", kind: "ancestor-symlink", wantStatus: 1},
		{name: "manifest ancestor becomes gitlink", kind: "ancestor-gitlink", wantStatus: 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := testRepository(t)
			if strings.HasPrefix(tc.kind, "ancestor-") {
				writeFile(t, "go.mod", []byte("module example.org/project\n\ngo 1.27\n"))
				if err := os.Mkdir("nested", 0700); err != nil {
					t.Fatal(err)
				}
				writeFile(t, filepath.Join("nested", "go.mod"), []byte("module example.org/nested\n\nrequire example.org/lib v1.0.0\n"))
				testGit(t, "add", "go.mod", "nested/go.mod")
				testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "nested manifest baseline")
				testGit(t, "rm", "-f", "--", "nested/go.mod")
				if err := os.Remove("nested"); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
			} else {
				writeFile(t, "go.mod", []byte("module example.org/project\n\ngo 1.27\n"))
				testGit(t, "add", "go.mod")
			}

			before, beforeStatus := runReviewReport(t)
			if beforeStatus != 0 || before.Decision != "ALLOW" {
				t.Fatalf("baseline review = %+v, status %d", before, beforeStatus)
			}

			realGit, err := exec.LookPath("git")
			if err != nil {
				t.Fatal(err)
			}
			head, err := exec.Command(realGit, "rev-parse", "HEAD").Output()
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("VEE_TEST_REAL_GIT", realGit)
			t.Setenv("VEE_TEST_HEAD", strings.TrimSpace(string(head)))
			t.Setenv("VEE_TEST_INDEX_MUTATION", tc.kind)
			marker := filepath.Join(repo, "index-mutation-complete")
			t.Setenv("VEE_TEST_INDEX_MARKER", marker)
			bin := t.TempDir()
			if err := os.WriteFile(filepath.Join(bin, "git"), []byte(`#!/bin/sh
for arg do
    if [ "$arg" = "cat-file" ] && [ ! -f "$VEE_TEST_INDEX_MARKER" ]; then
        case "$VEE_TEST_INDEX_MUTATION" in
            regular)
                printf 'unrelated\n' > unrelated-file
                "$VEE_TEST_REAL_GIT" -c core.hooksPath=/dev/null add -- unrelated-file || exit 1
                ;;
            symlink)
                ln -s missing-target unrelated-link || exit 1
                "$VEE_TEST_REAL_GIT" -c core.hooksPath=/dev/null add -- unrelated-link || exit 1
                ;;
            gitlink)
                "$VEE_TEST_REAL_GIT" update-index --add --cacheinfo "160000,$VEE_TEST_HEAD,unrelated-link" || exit 1
                ;;
            go-mod)
                printf 'module example.org/project\n\ngo 1.28\n' > go.mod
                "$VEE_TEST_REAL_GIT" -c core.hooksPath=/dev/null add -- go.mod || exit 1
                ;;
            go-work)
                printf 'go 1.27\nuse .\n' > go.work
                "$VEE_TEST_REAL_GIT" -c core.hooksPath=/dev/null add -- go.work || exit 1
                ;;
            ancestor-symlink)
                ln -s missing-target nested || exit 1
                "$VEE_TEST_REAL_GIT" -c core.hooksPath=/dev/null add -- nested || exit 1
                ;;
            ancestor-gitlink)
                "$VEE_TEST_REAL_GIT" update-index --add --cacheinfo "160000,$VEE_TEST_HEAD,nested" || exit 1
                ;;
            *)
                exit 1
                ;;
        esac
        touch "$VEE_TEST_INDEX_MARKER" || exit 1
    fi
done
exec "$VEE_TEST_REAL_GIT" "$@"
`), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

			after, afterStatus := runReviewReport(t)
			if _, err := os.Stat(marker); err != nil {
				t.Fatalf("Git index mutation did not run: %v", err)
			}
			if afterStatus != tc.wantStatus {
				t.Fatalf("review status = %d, want %d: %+v", afterStatus, tc.wantStatus, after)
			}
			if tc.wantStatus == 0 {
				if after.Decision != "ALLOW" || len(after.Reasons) != 0 || after.Index != before.Index ||
					!reflect.DeepEqual(after.Changes, before.Changes) {
					t.Fatalf("unrelated %s changed review: before %+v, after %+v", tc.kind, before, after)
				}
				return
			}
			if after.Decision != "BLOCK" || !slices.Contains(after.Reasons, "snapshot_changed_during_review") ||
				!reflect.DeepEqual(after.Changes, before.Changes) {
				t.Fatalf("relevant %s change was not detected against the original snapshot: %+v", tc.kind, after)
			}
		})
	}
}

func runReviewReport(t *testing.T) (review.Report, int) {
	t.Helper()
	var stdout, stderr strings.Builder
	status := Run(context.Background(), []string{"review", "--staged", "--format", "json"}, &stdout, &stderr, time.Now())
	if stdout.Len() == 0 {
		t.Fatalf("review emitted no report: %s", stderr.String())
	}
	var result review.Report
	if err := json.Unmarshal([]byte(stdout.String()), &result); err != nil {
		t.Fatalf("decode review report: %v, stderr %q", err, stderr.String())
	}
	return result, status
}

// installRevisionGitWrapper runs script before each Git command in this test.
func installRevisionGitWrapper(t *testing.T, script string) {
	t.Helper()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	wrapper := "#!/bin/sh\n" + script + "\n" + `exec "$REAL_GIT" "$@"` + "\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(wrapper), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REAL_GIT", realGit)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}
