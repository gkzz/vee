package cli

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func checkDiff(t *testing.T, status int, want string) string {
	t.Helper()
	var out, diag bytes.Buffer
	got := Run(t.Context(), []string{"diff", "--staged"}, &out, &diag, time.Time{})
	if got != status || out.String() != want || (diag.Len() == 0) != (status == 0) {
		t.Fatalf("exit %d, stdout %q, stderr %q; want exit %d, stdout %q", got, out.String(), diag.String(), status, want)
	}
	return diag.String()
}

func TestDiffStaged(t *testing.T) {
	testRepository(t)
	writeFile(t, "go.mod", []byte("broken unstaged edit"))
	checkDiff(t, 0, "go.mod\n  ↑ example.org/lib  v1.0.0 → v1.1.0\n\n1 changed requirement\n")
}

func TestDiffSelectedIndex(t *testing.T) {
	repo := testRepository(t)
	index := filepath.Join(repo, "alternate")
	t.Setenv("GIT_INDEX_FILE", index)
	testGit(t, "read-tree", "HEAD")
	checkDiff(t, 0, "No Go requirement changes.\n")
	writeFile(t, "go.mod", []byte("module example.org/project\nrequire example.org/lib v1.0.1\n"))
	testGit(t, "add", "go.mod")
	before, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	checkDiff(t, 0, "go.mod\n  ↑ example.org/lib  v1.0.0 → v1.0.1\n\n1 changed requirement\n")
	if after, err := os.ReadFile(index); err != nil || !bytes.Equal(before, after) {
		t.Fatalf("index changed or unreadable: %v", err)
	}
}

func TestDiffOrderingAndScope(t *testing.T) {
	initTestRepository(t)
	if err := os.Mkdir("a", 0700); err != nil {
		t.Fatal(err)
	}
	const header = "module example.org/project\nreplace example.org/a => ../local\nexclude example.org/b v1.2.0\n"
	writeFile(t, "go.work", []byte("go 1.26\nuse .\n"))
	writeFile(t, "go.mod", []byte(header+"require example.org/b v1.1.0\nrequire example.org/a v1.0.0\nrequire example.org/c v1.0.0+first\n"))
	writeFile(t, "a/go.mod", []byte("module example.org/a\nrequire example.org/z v1.0.0\n"))
	testGit(t, "add", ".")
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
	writeFile(t, "go.mod", []byte(header+"require example.org/c v1.0.0+second\nrequire example.org/b v1.0.0\nrequire example.org/a v1.1.0\n"))
	writeFile(t, "a/go.mod", []byte("module example.org/a\nrequire example.org/new v1.0.0\n"))
	testGit(t, "add", ".")
	checkDiff(t, 0, `a/go.mod
  + example.org/new  v1.0.0
  - example.org/z  v1.0.0

go.mod
  ↑ example.org/a  v1.0.0 → v1.1.0
  ↓ example.org/b  v1.1.0 → v1.0.0
  = example.org/c  v1.0.0+first → v1.0.0+second (equal precedence)

5 changed requirements
`)
}

func TestDiffUnknownOrder(t *testing.T) {
	initTestRepository(t)
	// CheckPathMajor allows the historical v0.0.0- prefix on .v1 paths.
	const prefix = "module example.org/app\nrequire gopkg.in/lib.v1 "
	writeFile(t, "go.mod", []byte(prefix+"v0.0.0-01\n"))
	testGit(t, "add", ".")
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
	writeFile(t, "go.mod", []byte(prefix+"v1.0.0\n"))
	testGit(t, "add", ".")
	checkDiff(t, 0, "go.mod\n  ? gopkg.in/lib.v1  v0.0.0-01 → v1.0.0 (version ordering unknown)\n\n1 changed requirement\n")
}

func TestDiffMoves(t *testing.T) {
	testRepository(t)
	testGit(t, "restore", "--staged", "--worktree", "go.mod")
	for _, dir := range []string{"new", "other"} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	testGit(t, "mv", "go.mod", "new/go.mod")
	checkDiff(t, 0, "No Go requirement changes.\n")
	writeFile(t, "other/go.mod", []byte("module example.org/project\nrequire example.org/extra v1.0.0\n"))
	testGit(t, "add", ".")
	if diag := checkDiff(t, 1, "Comparison incomplete\n"); !strings.Contains(diag, "ambiguous") {
		t.Fatal(diag)
	}
}

func TestDiffIncomplete(t *testing.T) {
	for _, kind := range []string{"symlink", "ancestor", "identity"} {
		t.Run(kind, func(t *testing.T) {
			testRepository(t)
			if err := os.Mkdir("old", 0700); err != nil {
				t.Fatal(err)
			}
			writeFile(t, "old/go.mod", []byte("module example.org/old\nrequire example.org/gone v1.0.0\n"))
			testGit(t, "add", "old")
			testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "nested", "--", "old")
			switch kind {
			case "identity":
				writeFile(t, "old/go.mod", []byte("module example.org/new\n"))
			case "symlink", "ancestor":
				testGit(t, "rm", "-q", "old/go.mod")
				target := "old"
				if kind == "symlink" {
					if err := os.MkdirAll("old", 0700); err != nil {
						t.Fatal(err)
					}
					target = "old/go.mod"
				}
				if err := os.Symlink("missing", target); err != nil {
					t.Fatal(err)
				}
			}
			testGit(t, "add", "-A")
			diag := checkDiff(t, 1, "Comparison incomplete\n\ngo.mod\n  ↑ example.org/lib  v1.0.0 → v1.1.0\n")
			if !strings.Contains(diag, "old/go.mod") {
				t.Fatal(diag)
			}
		})
	}
}

func TestDiffFailures(t *testing.T) {
	t.Chdir(t.TempDir())
	checkDiff(t, 1, "")
	testRepository(t)
	writeFile(t, "go.mod", []byte("invalid manifest\n"))
	testGit(t, "add", "go.mod")
	checkDiff(t, 1, "")
}

func TestDiffRevalidation(t *testing.T) {
	for _, action := range []string{"change", "fail"} {
		t.Run(action, func(t *testing.T) {
			repo := testRepository(t)
			realGit, err := exec.LookPath("git")
			if err != nil {
				t.Fatal(err)
			}
			bin := t.TempDir()
			t.Setenv("REAL_GIT", realGit)
			t.Setenv("ACTION", action)
			t.Setenv("MARKER", filepath.Join(repo, "captured"))
			script := `#!/bin/sh
for arg do
 case "$arg" in
 cat-file) touch "$MARKER" ;;
 ls-files)
   if test -f "$MARKER"; then
     if test "$ACTION" = fail; then exit 1; fi
     "$REAL_GIT" read-tree HEAD || exit 1
   fi ;;
 esac
done
exec "$REAL_GIT" "$@"
`
			if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			if diag := checkDiff(t, 1, ""); !strings.Contains(diag, "retry") {
				t.Fatal(diag)
			}
		})
	}
}

func TestDiffArguments(t *testing.T) {
	for _, args := range [][]string{{"diff"}, {"diff", "--staged", "--format", "json"}, {"diff", "main...HEAD"}, {"diff", "--staged", "--allow-osv"}} {
		var out, diag bytes.Buffer
		if code := Run(t.Context(), args, &out, &diag, time.Time{}); code != 2 || out.Len() != 0 || !strings.Contains(diag.String(), "diff --staged") {
			t.Errorf("%v: %d %q %q", args, code, out.String(), diag.String())
		}
	}
}

func TestDiffManifestAdditionAndRemoval(t *testing.T) {
	initTestRepository(t)
	const dir = "nested\npath"
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	name := dir + "/go.mod"
	writeFile(t, name, []byte("module example.org/project\nrequire example.org/lib v1.0.0\n"))
	testGit(t, "add", "-N", name)
	checkDiff(t, 0, "No Go requirement changes.\n")
	testGit(t, "add", name)
	const heading = `"nested\npath/go.mod"` + "\n"
	checkDiff(t, 0, heading+"  + example.org/lib  v1.0.0\n\n1 changed requirement\n")
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "initial")
	testGit(t, "rm", "-q", name)
	checkDiff(t, 0, heading+"  - example.org/lib  v1.0.0\n\n1 changed requirement\n")
}

func TestDiffOutputFailure(t *testing.T) {
	testRepository(t)
	reader, writer := io.Pipe()
	reader.Close()
	defer writer.Close()
	var diag bytes.Buffer
	if code := Run(t.Context(), []string{"diff", "--staged"}, writer, &diag, time.Time{}); code != 1 || diag.Len() == 0 {
		t.Fatalf("exit %d, stderr %q", code, diag.String())
	}
}
