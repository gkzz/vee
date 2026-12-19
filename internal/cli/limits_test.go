package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestStagedManifestLimitIncludesUnchangedManifestDuringMove(t *testing.T) {
	for _, format := range []string{"default", "json"} {
		t.Run(format, func(t *testing.T) {
			repo := initTestRepository(t)
			large := "module example.org/project\n\ngo 1.26\n\n//" + strings.Repeat("x", 1<<20) + "\n"
			if err := os.Mkdir("old", 0700); err != nil {
				t.Fatal(err)
			}
			writeFile(t, "go.mod", []byte(large))
			writeFile(t, "old/go.mod", []byte("module example.org/moved\n"))
			testGit(t, "add", "old/go.mod", "go.mod")
			testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
			if err := os.Mkdir("new", 0700); err != nil {
				t.Fatal(err)
			}
			testGit(t, "mv", "old/go.mod", "new/go.mod")
			indexBefore, err := os.ReadFile(filepath.Join(repo, ".git", "index"))
			if err != nil {
				t.Fatal(err)
			}
			headBefore := strings.TrimSpace(string(mustGitOutput(t, "rev-parse", "HEAD")))
			worktreeBefore, err := os.ReadFile("new/go.mod")
			if err != nil {
				t.Fatal(err)
			}
			args := []string{"diff", "--staged"}
			if format == "json" {
				args = append(args, "--json")
			}
			var out, diag bytes.Buffer
			code := Run(t.Context(), args, &out, &diag)
			message := strings.ToLower(diag.String())
			if code != 1 || out.Len() != 0 || !strings.Contains(message, "comparison") || !strings.Contains(message, "1048576") || !strings.Contains(message, "cat-file") || !strings.Contains(message, "manifest") {
				t.Fatalf("exit %d stdout %q stderr %q, want limit failure with empty stdout", code, out.String(), diag.String())
			}
			indexAfter, err := os.ReadFile(filepath.Join(repo, ".git", "index"))
			if err != nil || !bytes.Equal(indexBefore, indexAfter) {
				t.Fatalf("index changed or unreadable: %v", err)
			}
			if headAfter := strings.TrimSpace(string(mustGitOutput(t, "rev-parse", "HEAD"))); headAfter != headBefore {
				t.Fatalf("HEAD changed from %s to %s", headBefore, headAfter)
			}
			if after, err := os.ReadFile("new/go.mod"); err != nil || !bytes.Equal(worktreeBefore, after) {
				t.Fatalf("worktree changed or unreadable: %v", err)
			}
		})
	}
}

func TestStagedStderrLimitDuringRevalidation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Git wrapper requires a POSIX shell")
	}
	for _, format := range []string{"default", "json"} {
		t.Run(format, func(t *testing.T) {
			repo := testRepository(t)
			counter := filepath.Join(t.TempDir(), "ls-files-count")
			t.Setenv("VEE_TEST_LS_FILES_COUNT", counter)
			installGitWrapper(t, `
if [ "$7" = ls-files ]; then
  if [ -f "$VEE_TEST_LS_FILES_COUNT" ]; then dd if=/dev/zero bs=65537 count=1 >&2 2>/dev/null; fi
  touch "$VEE_TEST_LS_FILES_COUNT"
fi`)
			args := []string{"diff", "--staged"}
			if format == "json" {
				args = append(args, "--json")
			}
			var out, diag bytes.Buffer
			if code := Run(t.Context(), args, &out, &diag); code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), "snapshot_revalidation_failed") || !strings.Contains(diag.String(), "ls-files") || !strings.Contains(diag.String(), "65536") {
				t.Fatalf("exit %d stdout %q stderr %q, want failed revalidation with empty stdout", code, out.String(), diag.String())
			}
			if _, err := os.Stat(filepath.Join(repo, ".git", "index")); err != nil {
				t.Fatalf("index missing after comparison: %v", err)
			}
		})
	}
}

func mustGitOutput(t *testing.T, args ...string) []byte {
	t.Helper()
	output, err := exec.Command("git", args...).Output()
	if err != nil {
		t.Fatal(fmt.Errorf("git %v: %w", args, err))
	}
	return output
}
