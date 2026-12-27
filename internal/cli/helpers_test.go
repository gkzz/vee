package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Git hooks can export paths to the caller's repository and index.
// Clear them before setup, including for commands invoked through Run.
func isolateTestGit(t *testing.T) {
	t.Helper()
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if !strings.HasPrefix(key, "GIT_") {
			continue
		}
		t.Setenv(key, "") // Restore the inherited value at cleanup.
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_NO_LAZY_FETCH", "1")
	t.Setenv("GIT_ALLOW_PROTOCOL", "file") // History fixtures clone local repositories.
	t.Setenv("GIT_AUTHOR_NAME", "vee")
	t.Setenv("GIT_AUTHOR_EMAIL", "vee@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "vee")
	t.Setenv("GIT_COMMITTER_EMAIL", "vee@example.invalid")
}

func initTestRepository(t *testing.T) string {
	t.Helper()
	isolateTestGit(t)
	repo := t.TempDir()
	t.Chdir(repo)
	testGit(t, "init", "-q")
	return repo
}

func testAddedRepository(t *testing.T) string {
	t.Helper()
	repo := initTestRepository(t)
	writeFile(t, "go.mod", []byte("module example.org/project\n\ngo 1.27\n"))
	testGit(t, "add", "go.mod")
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
	writeFile(t, "go.mod", []byte("module example.org/project\n\ngo 1.27\n\nrequire example.org/lib v1.0.0\n"))
	testGit(t, "add", "go.mod")
	return repo
}

func testRepository(t *testing.T) string {
	t.Helper()
	repo := initTestRepository(t)
	write := func(version string) {
		t.Helper()
		if err := os.WriteFile("go.mod", []byte("module example.org/project\n\ngo 1.27\n\nrequire example.org/lib "+version+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		testGit(t, "add", "go.mod")
	}
	write("v1.0.0")
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
	write("v1.1.0")
	return repo
}

func writeFile(t *testing.T, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func testGit(t *testing.T, args ...string) {
	t.Helper()
	output, err := exec.Command("git", append([]string{"-c", "core.hooksPath=/dev/null"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, output)
	}
}

func installGitWrapper(t *testing.T, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the Git wrapper requires direct execution of a POSIX shell script")
	}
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
