package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func checkDiff(t *testing.T, status int, want string) string {
	t.Helper()
	var out, diag bytes.Buffer
	got := Run(t.Context(), []string{"diff", "--staged"}, &out, &diag)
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
	checkDiff(t, 0, "No dependency changes.\n")
	checkDiffJSON(t, 0, `{"schemaVersion":1,"complete":true,"changes":[],"diagnostics":[]}`)
	writeFile(t, "go.mod", []byte("module example.org/project\nrequire example.org/lib v1.0.1\n"))
	testGit(t, "add", "go.mod")
	before, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	const want = "go.mod\n  ↑ example.org/lib  v1.0.0 → v1.0.1\n\n1 changed requirement\n"
	checkDiff(t, 0, want)

	// A same-named index under the caller's directory stages v1.1.0.
	if err := os.Mkdir("sub", 0700); err != nil {
		t.Fatal(err)
	}
	decoy, err := os.ReadFile(filepath.Join(repo, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join("sub", "alternate"), decoy)
	t.Setenv("GIT_INDEX_FILE", "alternate")
	checkDiff(t, 0, want)
	t.Chdir("sub")
	checkDiff(t, 0, want)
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
	checkDiffJSON(t, 0, `{"schemaVersion":1,"complete":true,"changes":[{"manager":"gomod","packageFile":"a/go.mod","depName":"example.org/new","before":null,"after":{"depType":"require","value":"v1.0.0"},"changeType":"added","versionChange":null},{"manager":"gomod","packageFile":"a/go.mod","depName":"example.org/z","before":{"depType":"require","value":"v1.0.0"},"after":null,"changeType":"removed","versionChange":null},{"manager":"gomod","packageFile":"go.mod","depName":"example.org/a","before":{"depType":"require","value":"v1.0.0"},"after":{"depType":"require","value":"v1.1.0"},"changeType":"modified","versionChange":"upgrade"},{"manager":"gomod","packageFile":"go.mod","depName":"example.org/b","before":{"depType":"require","value":"v1.1.0"},"after":{"depType":"require","value":"v1.0.0"},"changeType":"modified","versionChange":"downgrade"},{"manager":"gomod","packageFile":"go.mod","depName":"example.org/c","before":{"depType":"require","value":"v1.0.0+first"},"after":{"depType":"require","value":"v1.0.0+second"},"changeType":"modified","versionChange":"equalPrecedence"}],"diagnostics":[]}`)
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
	checkDiffJSON(t, 0, `{"schemaVersion":1,"complete":true,"changes":[{"manager":"gomod","packageFile":"go.mod","depName":"gopkg.in/lib.v1","before":{"depType":"require","value":"v0.0.0-01"},"after":{"depType":"require","value":"v1.0.0"},"changeType":"modified","versionChange":"unknown"}],"diagnostics":[]}`)
}

func checkDiffJSON(t *testing.T, status int, want string) {
	t.Helper()
	var out, diag bytes.Buffer
	code := Run(t.Context(), []string{"diff", "--staged", "--json"}, &out, &diag)
	if code != status || diag.Len() != 0 || !strings.HasSuffix(out.String(), "\n") {
		t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), diag.String())
	}
	var got, expected map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatal(err)
	}
	// Messages can change independently of the machine-readable codes.
	diagnostics, ok := got["diagnostics"].([]any)
	if !ok {
		t.Fatalf("expected diagnostics array: %s", out.String())
	}
	for _, item := range diagnostics {
		d, _ := item.(map[string]any)
		message, _ := d["message"].(string)
		if strings.TrimSpace(message) == "" {
			t.Fatalf("missing diagnostic message: %v", item)
		}
		delete(d, "message")
	}
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("got %s want %s", out.String(), want)
	}
}

func TestDiffOverlappingIssues(t *testing.T) {
	testRepository(t)
	if err := os.Mkdir("nested", 0700); err != nil {
		t.Fatal(err)
	}
	testGit(t, "mv", "go.mod", "nested/go.mod")
	if err := os.Symlink("nested/go.mod", "go.mod"); err != nil {
		t.Fatal(err)
	}
	testGit(t, "add", "go.mod")
	const primary = "go.mod: ambiguous manifest move\ngo.mod: not a regular file\nnested/go.mod: ambiguous manifest move\n"
	if diag := checkDiff(t, 1, "Comparison incomplete\n"); diag != primary {
		t.Fatalf("terminal diagnostics %q, want %q", diag, primary)
	}
	checkDiffJSON(t, 1, `{"schemaVersion":1,"complete":false,"changes":[],"diagnostics":[{"packageFile":"go.mod","code":"ambiguousManifestMove"},{"packageFile":"go.mod","code":"nonRegularManifest"},{"packageFile":"nested/go.mod","code":"ambiguousManifestMove"}]}`)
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
	checkDiff(t, 0, "No dependency changes.\n")
	writeFile(t, "new/go.mod", []byte("module example.org/project\nrequire example.org/lib v1.1.0\n"))
	testGit(t, "add", "new/go.mod")
	checkDiffJSON(t, 0, `{"schemaVersion":1,"complete":true,"changes":[{"manager":"gomod","packageFile":"new/go.mod","depName":"example.org/lib","before":{"depType":"require","value":"v1.0.0"},"after":{"depType":"require","value":"v1.1.0"},"changeType":"modified","versionChange":"upgrade"}],"diagnostics":[]}`)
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
			code := map[string]string{"identity": "moduleIdentityChanged", "symlink": "nonRegularManifest", "ancestor": "manifestAbsenceUnverified"}[kind]
			checkDiffJSON(t, 1, `{"schemaVersion":1,"complete":false,"changes":[{"manager":"gomod","packageFile":"go.mod","depName":"example.org/lib","before":{"depType":"require","value":"v1.0.0"},"after":{"depType":"require","value":"v1.1.0"},"changeType":"modified","versionChange":"upgrade"}],"diagnostics":[{"packageFile":"old/go.mod","code":"`+code+`"}]}`)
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
	for _, action := range []string{"change", "fail", "head-json", "fail-json", "change-json", "npm-json"} {
		t.Run(action, func(t *testing.T) {
			repo := testRepository(t)
			if action == "npm-json" {
				testGit(t, "read-tree", "HEAD")
				writeFile(t, "package.json", []byte(`{"dependencies":{"pkg":"1.0.0"}}`))
				testGit(t, "add", "package.json")
			}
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
 cat-file)
   touch "$MARKER"
   if test "$ACTION" = head-json; then
     "$REAL_GIT" -c core.hooksPath=/dev/null -c commit.gpgsign=false commit --allow-empty -qm moved --only || exit 1
   fi ;;
 ls-files)
   if test -f "$MARKER"; then
     if test "${ACTION%-json}" = fail; then exit 1; fi
     if test "$ACTION" = head-json; then break; fi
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
			if strings.HasSuffix(action, "-json") {
				var out, diag bytes.Buffer
				code := Run(t.Context(), []string{"diff", "--staged", "--json"}, &out, &diag)
				if code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), "retry") {
					t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), diag.String())
				}
				return
			}
			if diag := checkDiff(t, 1, ""); !strings.Contains(diag, "retry") {
				t.Fatal(diag)
			}
		})
	}
}

func TestDiffArguments(t *testing.T) {
	for _, args := range [][]string{
		{"diff"}, {"diff", "--staged", "--format", "xml"}, {"diff", "--staged", "--format"},
		{"diff", "main..HEAD"}, {"diff", "main"}, {"diff", "...HEAD"}, {"diff", "main..."},
		{"diff", "a...b...c"}, {"diff", "HEAD~1...HEAD"}, {"diff", "--help...HEAD"},
		{"diff", "main...HEAD", "--staged"}, {"diff", "--staged", "--allow-osv"},
	} {
		var out, diag bytes.Buffer
		if code := Run(t.Context(), args, &out, &diag); code != 2 || out.Len() != 0 || !strings.Contains(diag.String(), "diff --staged") {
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
	checkDiff(t, 0, "No dependency changes.\n")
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
	if code := Run(t.Context(), []string{"diff", "--staged"}, writer, &diag); code != 1 || diag.Len() == 0 {
		t.Fatalf("exit %d, stderr %q", code, diag.String())
	}
}

func TestDiffJSONDiagnosticsOrder(t *testing.T) {
	testRepository(t)
	for _, dir := range []string{"z", "a"} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("missing", dir+"/go.mod"); err != nil {
			t.Fatal(err)
		}
	}
	testGit(t, "add", "a", "z")
	checkDiffJSON(t, 1, `{"schemaVersion":1,"complete":false,"changes":[{"manager":"gomod","packageFile":"go.mod","depName":"example.org/lib","before":{"depType":"require","value":"v1.0.0"},"after":{"depType":"require","value":"v1.1.0"},"changeType":"modified","versionChange":"upgrade"}],"diagnostics":[{"packageFile":"a/go.mod","code":"nonRegularManifest"},{"packageFile":"z/go.mod","code":"nonRegularManifest"}]}`)
}

func TestDiffExplicitText(t *testing.T) {
	testRepository(t)
	var out, diag bytes.Buffer
	code := Run(t.Context(), []string{"diff", "--staged"}, &out, &diag)
	if code != 0 || diag.Len() != 0 {
		t.Fatalf("exit %d stderr %q", code, diag.String())
	}
	checkDiff(t, 0, out.String())
}

func TestDiffJSONFailures(t *testing.T) {
	checkFailure := func(t *testing.T, diagnostic string) {
		t.Helper()
		var out, diag bytes.Buffer
		code := Run(t.Context(), []string{"diff", "--staged", "--json"}, &out, &diag)
		if code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), diagnostic) {
			t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), diag.String())
		}
	}
	t.Run("parse", func(t *testing.T) {
		testRepository(t)
		writeFile(t, "go.mod", []byte("invalid manifest\n"))
		testGit(t, "add", "go.mod")
		checkFailure(t, "Cannot compare staged dependency declarations")
	})
	for _, kind := range []string{"change", "diagnostic"} {
		t.Run(kind, func(t *testing.T) {
			testRepository(t)
			if kind == "change" {
				stageInvalidUTF8Manifest(t, "100644", "module example.org/other\nrequire example.org/lib v1.0.0\n")
			} else {
				stageInvalidUTF8Manifest(t, "120000", "missing")
			}
			checkFailure(t, "invalid UTF-8 in manifest path")
		})
	}
}

func TestDiffRevisionResolution(t *testing.T) {
	testRepository(t)
	testGit(t, "-c", "tag.gpgSign=false", "tag", "v1.0.0")
	testGit(t, "branch", "origin/topic")
	testGit(t, "update-ref", "refs/remotes/origin/topic", "HEAD")
	revisionFailure(t, "origin/topic...HEAD", "ambiguous branch")
	short, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"missing", "v1.0.0", strings.TrimSpace(string(short))} {
		var out, diag bytes.Buffer
		if code := Run(t.Context(), []string{"diff", ref + "...HEAD", "--json"}, &out, &diag); code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), ref) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", ref, code, out.String(), diag.String())
		}
	}
}
