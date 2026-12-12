package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/review"
)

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

	result := reviewOutput(t, time.Now(), 1)
	if result.Decision != "BLOCK" || !slices.Contains(result.Reasons, "snapshot_changed_during_review") {
		t.Fatalf("index change was not reported: %+v", result)
	}
	if data, err := os.ReadFile(unexpectedIndex); !os.IsNotExist(err) {
		t.Fatalf("Git operations did not use the fixed index: %s (%v)", data, err)
	}
}

func TestReviewIgnoresUnrelatedNonRegularIndexChanges(t *testing.T) {
	for _, entry := range []string{"symlink", "gitlink"} {
		t.Run(entry, func(t *testing.T) {
			repo := testRepository(t)
			writeFile(t, "go.mod", []byte("module example.org/project\n\ngo 1.27\n"))
			testGit(t, "add", "go.mod")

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
			marker := filepath.Join(repo, "index-entry-added")
			t.Setenv("VEE_TEST_INDEX_MARKER", marker)
			t.Setenv("VEE_TEST_INDEX_ENTRY", entry)
			bin := t.TempDir()
			if err := os.WriteFile(filepath.Join(bin, "git"), []byte(`#!/bin/sh
for arg do
    if [ "$arg" = "cat-file" ] && [ ! -f "$VEE_TEST_INDEX_MARKER" ]; then
        touch "$VEE_TEST_INDEX_MARKER" || exit 1
        if [ "$VEE_TEST_INDEX_ENTRY" = "symlink" ]; then
            "$VEE_TEST_REAL_GIT" -c core.hooksPath=/dev/null add -- unrelated-link || exit 1
        else
            "$VEE_TEST_REAL_GIT" update-index --add --cacheinfo "160000,$VEE_TEST_HEAD,unrelated-link" || exit 1
        fi
    fi
done
exec "$VEE_TEST_REAL_GIT" "$@"
`), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

			if entry == "symlink" {
				if err := os.Symlink("missing-target", "unrelated-link"); err != nil {
					t.Fatal(err)
				}
			}
			result := reviewOutput(t, time.Now(), 0)
			if result.Decision != "ALLOW" || len(result.Reasons) != 0 {
				t.Fatalf("unrelated %s changed the review: %+v", entry, result)
			}
			if _, err := os.Stat(marker); err != nil {
				t.Fatalf("Git index mutation did not run: %v", err)
			}
		})
	}
}
