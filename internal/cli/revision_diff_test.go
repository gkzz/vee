package cli

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestDiffRevisionsUsesMergeBaseAndCommittedTrees(t *testing.T) {
	initTestRepository(t)
	writeRevisionManifest(t, "example.org/x", "v1.0.0", "example.org/y", "v1.0.0", "example.org/z", "v1.2.0")
	commitRevision(t, "base")
	testGit(t, "branch", "-M", "main")
	testGit(t, "checkout", "-b", "topic")
	writeRevisionManifest(t, "example.org/x", "v1.0.0", "example.org/y", "v1.2.0", "example.org/z", "v1.0.0")
	commitRevision(t, "topic update")
	testGit(t, "checkout", "main")
	writeRevisionManifest(t, "example.org/x", "v1.2.0", "example.org/y", "v1.0.0", "example.org/z", "v1.2.0")
	commitRevision(t, "main update")
	testGit(t, "checkout", "topic")
	testGit(t, "update-ref", "refs/remotes/origin/main", "main")

	// The selected trees are pinned at invocation start. Neither staged nor
	// unstaged edits may affect a revision comparison.
	writeRevisionManifest(t, "example.org/x", "v1.0.0", "example.org/y", "v1.9.0", "example.org/z", "v1.9.0")
	testGit(t, "add", "go.mod")
	writeFile(t, "go.mod", []byte("invalid worktree manifest"))

	want := "go.mod\n  ↑ example.org/y  v1.0.0 → v1.2.0\n  ↓ example.org/z  v1.2.0 → v1.0.0\n\n2 changed requirements\n"
	checkRevisionDiff(t, []string{"diff", "origin/main...HEAD"}, 0, want, "")
	checkRevisionDiff(t, []string{"diff", "main...HEAD", "--json"}, 0,
		`{"schemaVersion":1,"complete":true,"changes":[{"manager":"gomod","packageFile":"go.mod","depName":"example.org/y","before":{"depType":"require","value":"v1.0.0"},"after":{"depType":"require","value":"v1.2.0"},"changeType":"modified","versionChange":"upgrade"},{"manager":"gomod","packageFile":"go.mod","depName":"example.org/z","before":{"depType":"require","value":"v1.2.0"},"after":{"depType":"require","value":"v1.0.0"},"changeType":"modified","versionChange":"downgrade"}],"diagnostics":[]}`+"\n", "")
	sha := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
	checkRevisionDiff(t, []string{"diff", "main..." + sha}, 0, want, "")
}

func TestDiffRevisionsEmptyAndPartialReport(t *testing.T) {
	initTestRepository(t)
	writeRevisionManifest(t, "example.org/lib", "v1.0.0")
	commitRevision(t, "base")
	sha := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
	checkRevisionDiff(t, []string{"diff", sha + "...HEAD"}, 0, "No dependency changes.\n", "")

	if err := os.Mkdir("nested", 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, "nested/go.mod", []byte("module example.org/nested\nrequire example.org/old v1.0.0\n"))
	testGit(t, "add", ".")
	commitRevision(t, "nested manifest")
	sha = strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
	writeRevisionManifest(t, "example.org/lib", "v1.1.0")
	testGit(t, "rm", "-q", "nested/go.mod")
	if err := os.MkdirAll("nested", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", "nested/go.mod"); err != nil {
		t.Fatal(err)
	}
	testGit(t, "add", "-A")
	commitRevision(t, "partial comparison")
	var out, diag bytes.Buffer
	code := Run(t.Context(), []string{"diff", sha + "...HEAD"}, &out, &diag)
	want := "Comparison incomplete\n\ngo.mod\n  ↑ example.org/lib  v1.0.0 → v1.1.0\n"
	if code != 1 || out.String() != want || !strings.Contains(diag.String(), "nested/go.mod") {
		t.Fatalf("exit %d stdout %q stderr %q; want partial report %q", code, out.String(), diag.String(), want)
	}
}

func TestDiffRevisionSameRefPinsFirstResolvedCommit(t *testing.T) {
	initTestRepository(t)
	writeRevisionManifest(t, "example.org/lib", "v1.0.0")
	commitRevision(t, "parent")
	parent := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
	writeRevisionManifest(t, "example.org/lib", "v1.1.0")
	commitRevision(t, "child")
	child := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
	testGit(t, "update-ref", "HEAD", parent)
	// Move HEAD immediately after Git prints the original ID. A second
	// resolution would now see the upgrade in the child commit.
	t.Setenv("VEE_TEST_ADVANCE_TO", child)
	installGitWrapper(t, `
for arg do
    if [ "$arg" = "show-ref" ]; then
        "$REAL_GIT" "$@" || exit 1
        exec "$REAL_GIT" -c core.hooksPath=/dev/null update-ref HEAD "$VEE_TEST_ADVANCE_TO"
    fi
done
`)
	checkRevisionDiff(t, []string{"diff", "HEAD...HEAD"}, 0, "No dependency changes.\n", "")
	if got := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD"))); got != child {
		t.Fatalf("wrapper did not advance HEAD: got %s, want %s", got, child)
	}
}

func writeRevisionManifest(t *testing.T, requirements ...string) {
	t.Helper()
	var manifest strings.Builder
	manifest.WriteString("module example.org/project\n\ngo 1.27\n\nrequire (\n")
	for i := 0; i < len(requirements); i += 2 {
		manifest.WriteString("\t" + requirements[i] + " " + requirements[i+1] + "\n")
	}
	manifest.WriteString(")\n")
	writeFile(t, "go.mod", []byte(manifest.String()))
	testGit(t, "add", "go.mod")
}

func revisionGitOutput(t *testing.T, args ...string) []byte {
	t.Helper()
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return out
}

func commitRevision(t *testing.T, message string) {
	t.Helper()
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", message)
}

func checkRevisionDiff(t *testing.T, args []string, status int, want, wantErr string) {
	t.Helper()
	var out, diag bytes.Buffer
	code := Run(t.Context(), args, &out, &diag)
	if code != status || out.String() != want || (wantErr == "" && diag.Len() != 0) || (wantErr != "" && !strings.Contains(diag.String(), wantErr)) {
		t.Fatalf("args %v: exit %d stdout %q stderr %q; want exit %d stdout %q stderr containing %q", args, code, out.String(), diag.String(), status, want, wantErr)
	}
}
