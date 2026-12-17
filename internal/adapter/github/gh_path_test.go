package github

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFindGHSkipsUnsafePATH(t *testing.T) {
	worktree := t.TempDir()
	cwd := t.TempDir()
	t.Chdir(cwd)
	installGHCandidate(t, cwd)
	installGHCandidate(t, worktree)
	trusted := t.TempDir()
	want, err := filepath.EvalSymlinks(installGHCandidate(t, trusted))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", strings.Join([]string{".", cwd, worktree, trusted}, string(os.PathListSeparator)))

	gh, path, err := findGH(worktree)
	if err != nil || gh != want || path != filepath.Dir(want) {
		t.Fatalf("findGH() = %q, %q, %v; want %q with only the trusted PATH entry", gh, path, err, want)
	}
}

func TestFindGHRejectsWorktreeSymlinks(t *testing.T) {
	worktree := t.TempDir()
	worktreeGH := installGHCandidate(t, worktree)
	external := t.TempDir()
	if err := os.Symlink(worktreeGH, filepath.Join(external, filepath.Base(worktreeGH))); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("cannot create test symlink: %v", err)
		}
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "linked-worktree")
	if err := os.Symlink(worktree, alias); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", strings.Join([]string{alias, external}, string(os.PathListSeparator)))
	if _, _, err := findGH(worktree); !errors.Is(err, ErrGHExecutable) {
		t.Fatalf("findGH() error = %v, want ErrGHExecutable", err)
	}
}

func TestFindGHSkipsSymlinkChainThroughWorktree(t *testing.T) {
	worktree := t.TempDir()
	realDir := t.TempDir()
	realCandidate := installGHCandidate(t, realDir)
	ghName := filepath.Base(realCandidate)

	selectorDir := filepath.Join(worktree, "selector")
	if err := os.Mkdir(selectorDir, 0o700); err != nil {
		t.Fatal(err)
	}
	returnLink := filepath.Join(worktree, "return")
	if err := os.Symlink(realDir, returnLink); err != nil {
		t.Skipf("cannot create test symlink: %v", err)
	}
	selector := filepath.Join(selectorDir, ghName)
	if err := os.Symlink(filepath.Join("..", "return", ghName), selector); err != nil {
		t.Fatal(err)
	}

	pathDir := t.TempDir()
	if err := os.Symlink(selector, filepath.Join(pathDir, ghName)); err != nil {
		t.Fatal(err)
	}
	trustedDir := t.TempDir()
	want, err := filepath.EvalSymlinks(installGHCandidate(t, trustedDir))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", strings.Join([]string{pathDir, trustedDir}, string(os.PathListSeparator)))

	got, _, err := findGH(worktree)
	if err != nil || got != want {
		t.Fatalf("findGH() = %q, %v; want trusted candidate %q", got, err, want)
	}
}

func TestFindGHSkipsPATHDirectorySymlinkThroughWorktree(t *testing.T) {
	worktree := t.TempDir()
	realDir := t.TempDir()
	installGHCandidate(t, realDir)
	worktreeSelector := filepath.Join(worktree, "selected-bin")
	if err := os.Symlink(realDir, worktreeSelector); err != nil {
		t.Skipf("cannot create test symlink: %v", err)
	}
	pathAlias := filepath.Join(t.TempDir(), "bin")
	if err := os.Symlink(worktreeSelector, pathAlias); err != nil {
		t.Fatal(err)
	}

	trustedDir := t.TempDir()
	want, err := filepath.EvalSymlinks(installGHCandidate(t, trustedDir))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", strings.Join([]string{pathAlias, trustedDir}, string(os.PathListSeparator)))

	got, _, err := findGH(worktree)
	if err != nil || got != want {
		t.Fatalf("findGH() = %q, %v; want trusted candidate %q", got, err, want)
	}
}

func TestFindGHAllowsTrustedSymlinkWithParentComponent(t *testing.T) {
	worktree := t.TempDir()
	trustedRoot := t.TempDir()
	realDir := filepath.Join(trustedRoot, "real-bin")
	if err := os.Mkdir(realDir, 0o700); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(installGHCandidate(t, realDir))
	if err != nil {
		t.Fatal(err)
	}
	linkParent := filepath.Join(trustedRoot, "links")
	if err := os.Mkdir(linkParent, 0o700); err != nil {
		t.Fatal(err)
	}
	pathAlias := filepath.Join(linkParent, "bin")
	if err := os.Symlink(filepath.Join("..", "real-bin"), pathAlias); err != nil {
		t.Skipf("cannot create test symlink: %v", err)
	}
	t.Setenv("PATH", pathAlias)

	got, _, err := findGH(worktree)
	if err != nil || got != want {
		t.Fatalf("findGH() = %q, %v; want trusted candidate %q", got, err, want)
	}
}

func TestFindGHRejectsCaseVariantWorktreePath(t *testing.T) {
	worktree := t.TempDir()
	worktreeGH, err := filepath.Abs(installGHCandidate(t, worktree))
	if err != nil {
		t.Fatal(err)
	}
	alias := togglePathCase(worktree)
	info, err := os.Stat(alias)
	if err != nil {
		t.Skipf("filesystem does not resolve a case-variant path: %v", err)
	}
	worktreeInfo, err := os.Stat(worktree)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(worktreeInfo, info) {
		t.Skip("filesystem is case-sensitive")
	}

	pathDir := t.TempDir()
	caseVariantCandidate := filepath.Join(alias, filepath.Base(worktreeGH))
	if err := os.Symlink(caseVariantCandidate, filepath.Join(pathDir, filepath.Base(worktreeGH))); err != nil {
		t.Skipf("cannot create test symlink: %v", err)
	}
	t.Setenv("PATH", pathDir)

	if _, _, err := findGH(worktree); !errors.Is(err, ErrGHExecutable) {
		t.Fatalf("findGH() error = %v, want ErrGHExecutable", err)
	}
}

func togglePathCase(path string) string {
	var result strings.Builder
	for _, r := range path {
		switch {
		case r >= 'a' && r <= 'z':
			result.WriteRune(r - ('a' - 'A'))
		case r >= 'A' && r <= 'Z':
			result.WriteRune(r + ('a' - 'A'))
		default:
			result.WriteRune(r)
		}
	}
	return result.String()
}

func installGHCandidate(t *testing.T, dir string) string {
	t.Helper()
	name := "gh"
	if runtime.GOOS == "windows" {
		name = "gh.exe"
		t.Setenv("PATHEXT", ".EXE")
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}
