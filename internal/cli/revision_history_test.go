package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDiffRevisionMissingBlobDoesNotFetch(t *testing.T) {
	source := testAddedRepository(t)
	testGit(t, "branch", "-M", "main")
	testGit(t, "checkout", "-b", "topic")
	commitRevision(t, "topic")
	// Serve objects from the local fixture only. Skip checkout to keep the blobs missing.
	clone := filepath.Join(t.TempDir(), "partial")
	testGit(t, "clone", "--filter=blob:none", "--no-local", "--no-checkout",
		"--upload-pack=git -c uploadpack.allowFilter=true upload-pack", "--", source, clone)
	t.Chdir(clone)
	testGit(t, "branch", "main", "origin/main")
	goModBlob := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "main:go.mod")))
	missing := revisionGitOutput(t, "rev-list", "--objects", "--missing=print", "HEAD")
	if !strings.Contains(string(missing), "?"+goModBlob) {
		t.Fatalf("go.mod blob %s is not missing after filtered clone: %s", goModBlob, missing)
	}

	trace := filepath.Join(t.TempDir(), "git-trace")
	t.Setenv("TEST_TRACE", trace)
	installRevisionGitWrapper(t, `export GIT_TRACE="$TEST_TRACE"`)
	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), []string{"diff", "main...HEAD", "--format", "json"}, &stdout, &stderr, time.Time{})
	if code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "cat-file") {
		t.Fatalf("got exit %d, stdout %q, stderr %q; want missing go.mod failure", code, stdout.String(), stderr.String())
	}
	data, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "cat-file blob "+goModBlob) || strings.Contains(string(data), "fetch") {
		t.Fatalf("expected a blob read attempt without fetch, trace: %s", data)
	}
	after := revisionGitOutput(t, "rev-list", "--objects", "--missing=print", "HEAD")
	if !strings.Contains(string(after), "?"+goModBlob) {
		t.Fatalf("go.mod blob was fetched during comparison: %s", after)
	}
}

func TestDiffRevisionHistoryFailures(t *testing.T) {
	t.Run("unrelated histories", func(t *testing.T) {
		testAddedRepository(t)
		testGit(t, "branch", "base")
		testGit(t, "checkout", "--orphan", "unrelated")
		commitRevision(t, "unrelated")
		revisionFailure(t, "base...HEAD", "merge base")
	})

	t.Run("multiple best bases", func(t *testing.T) {
		testAddedRepository(t)
		testGit(t, "branch", "-M", "left")
		testGit(t, "branch", "right")
		commitRevision(t, "left")
		left := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
		testGit(t, "checkout", "right")
		testGit(t, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "right")
		testGit(t, "-c", "commit.gpgsign=false", "merge", "--no-ff", "-s", "ours", left, "-m", "merge left")
		testGit(t, "checkout", "left")
		testGit(t, "-c", "commit.gpgsign=false", "merge", "--no-ff", "-s", "ours", "right^1", "-m", "merge right")
		revisionFailure(t, "left...right", "multiple merge bases")
	})

	t.Run("shallow history", func(t *testing.T) {
		source := testAddedRepository(t)
		testGit(t, "branch", "-M", "topic")
		testGit(t, "branch", "main")
		commitRevision(t, "topic")
		testGit(t, "checkout", "main")
		testGit(t, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "main")
		shallow := filepath.Join(t.TempDir(), "shallow")
		testGit(t, "clone", "--depth=1", "--no-local", "--no-single-branch", "--", source, shallow)
		t.Chdir(shallow)
		revisionFailure(t, "main...origin/topic", "history")
		if got := string(revisionGitOutput(t, "rev-parse", "--is-shallow-repository")); got != "true\n" {
			t.Fatalf("unexpected shallow state %q", got)
		}
	})
}

func revisionFailure(t *testing.T, rangeArg, diagnostic string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), []string{"diff", rangeArg}, &stdout, &stderr, time.Time{})
	if code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), diagnostic) {
		t.Fatalf("got exit %d, stdout %q, stderr %q; want exit 1, empty stdout and %q diagnostic", code, stdout.String(), stderr.String(), diagnostic)
	}
}

func TestDiffRevisionShallowRoots(t *testing.T) {
	source := testAddedRepository(t)
	tree := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD^{tree}")))
	commit := func(message string, parents ...string) string {
		args := []string{"-c", "commit.gpgsign=false", "commit-tree", tree, "-m", message}
		for _, p := range parents {
			args = append(args, "-p", p)
		}
		return strings.TrimSpace(string(revisionGitOutput(t, args...)))
	}
	base := commit("base", commit("older", "HEAD"))
	main := commit("main", base)
	testGit(t, "update-ref", "refs/heads/primary", main)
	for _, tc := range []struct {
		name, side string
		truncated  bool
	}{
		{"root", commit("independent"), false},
		{"cut", commit("side", commit("middle", commit("hidden"))), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testGit(t, "update-ref", "refs/heads/feature", commit("merge", base, tc.side))
			clone := filepath.Join(t.TempDir(), "clone")
			testGit(t, "clone", "--depth=3", "--no-local", "--no-single-branch", "--branch=primary", "--", source, clone)
			t.Chdir(clone)
			if string(revisionGitOutput(t, "rev-parse", "--is-shallow-repository")) != "true\n" {
				t.Fatal("expected shallow clone")
			}
			if tc.truncated {
				revisionFailure(t, "primary...origin/feature", "shallow history")
				return
			}
			checkRevisionDiff(t, []string{"diff", "primary...origin/feature"}, 0, "No Go requirement changes.\n", "")
		})
	}
}

func TestDiffRevisionHexBranches(t *testing.T) {
	testRepository(t)
	old := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
	commitRevision(t, "upgrade")
	for _, n := range []int{40, 64} {
		name := strings.Repeat("a", n)
		testGit(t, "branch", name, old)
		checkRevisionDiff(t, []string{"diff", name + "...HEAD"}, 0, "go.mod\n  ↑ example.org/lib  v1.0.0 → v1.1.0\n\n1 changed requirement\n", "")
	}
	testGit(t, "update-ref", "refs/heads/"+old, "HEAD")
	revisionFailure(t, old+"...HEAD", "ambiguous")
}
