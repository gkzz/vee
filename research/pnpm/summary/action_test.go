//go:build !private

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func actionFixture(t *testing.T) (string, string) {
	t.Helper()
	repo := t.TempDir()
	actionGit(t, repo, "init", "-q")
	actionGit(t, repo, "config", "user.name", "Test")
	actionGit(t, repo, "config", "user.email", "test@example.org")
	if err := os.WriteFile(filepath.Join(repo, "package.json"), []byte(`{"name":"private-root"}`), 0600); err != nil {
		t.Fatal(err)
	}
	lock := "lockfileVersion: \"9.0\"\nimporters: {.: {}}\n"
	if err := os.WriteFile(filepath.Join(repo, "pnpm-lock.yaml"), []byte(lock), 0600); err != nil {
		t.Fatal(err)
	}
	actionGit(t, repo, "add", ".")
	actionGit(t, repo, "commit", "-qm", "fixture")
	return repo, actionGit(t, repo, "rev-parse", "HEAD")
}

func TestActionSummary(t *testing.T) {
	repo, commit := actionFixture(t)
	got, status := actionSummary(repo, commit, commit, "false")
	want := "- No changes to package.json or pnpm-lock.yaml in selected locations.\n- All reachable dependency paths in scope were compared."
	if status != 0 || got != want {
		t.Fatalf("summary %q, status %d", got, status)
	}
	if strings.Contains(got, "private-root") || strings.Contains(got, repo) {
		t.Fatalf("summary exposed private input: %s", got)
	}
}

func TestActionSummaryWithUnavailableCoverageDoesNotGate(t *testing.T) {
	repo := t.TempDir()
	actionGit(t, repo, "init", "-q")
	actionGit(t, repo, "config", "user.name", "Test")
	actionGit(t, repo, "config", "user.email", "test@example.org")
	if err := os.WriteFile(filepath.Join(repo, "package.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "pnpm-lock.yaml"), []byte("lockfileVersion: \"9.0\"\nimporters: {.: {}}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	actionGit(t, repo, "add", ".")
	actionGit(t, repo, "commit", "-qm", "base")
	base := actionGit(t, repo, "rev-parse", "HEAD")
	actionGit(t, repo, "rm", "pnpm-lock.yaml")
	actionGit(t, repo, "commit", "-qm", "remove lock")
	head := actionGit(t, repo, "rev-parse", "HEAD")
	got, status := actionSummary(repo, base, head, "false")
	if status != 0 || !strings.Contains(got, "No dependency paths could be compared.") || !strings.Contains(got, "Review the Git diff") {
		t.Fatalf("summary %q, status %d", got, status)
	}
}

func TestActionSummaryRejectsInvalidInputs(t *testing.T) {
	valid := strings.Repeat("a", 40)
	for _, input := range []struct{ repo, base, head, counts string }{
		{"", valid, valid, "false"},
		{"repo", "bad", valid, "false"},
		{"repo", valid, valid, "true; echo unsafe"},
	} {
		if got, status := actionSummary(input.repo, input.base, input.head, input.counts); got != "" || status != 1 {
			t.Errorf("actionSummary(%q, %q, %q, %q) = %q, %d", input.repo, input.base, input.head, input.counts, got, status)
		}
	}
}

func TestActionSummaryBlindAndCountedOutput(t *testing.T) {
	repo := t.TempDir()
	actionGit(t, repo, "init", "-q")
	actionGit(t, repo, "config", "user.name", "Test")
	actionGit(t, repo, "config", "user.email", "test@example.org")
	if err := os.WriteFile(filepath.Join(repo, "package.json"), []byte(`{"dependencies":{"left":"*","right":"*"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	lock := `lockfileVersion: "9.0"
importers:
  .:
    dependencies:
      left: {specifier: "*", version: 1.0.0}
      right: {specifier: "*", version: 1.0.0}
snapshots:
  left@1.0.0:
    dependencies: {shared: 2.0.0}
  right@1.0.0:
    dependencies: {shared: 2.0.0}
  shared@2.0.0: {}
`
	lockPath := filepath.Join(repo, "pnpm-lock.yaml")
	if err := os.WriteFile(lockPath, []byte(lock), 0600); err != nil {
		t.Fatal(err)
	}
	actionGit(t, repo, "add", ".")
	actionGit(t, repo, "commit", "-qm", "base")
	base := actionGit(t, repo, "rev-parse", "HEAD")
	updated := strings.ReplaceAll(lock, "2.0.0", "1.0.0-01")
	if err := os.WriteFile(lockPath, []byte(updated), 0600); err != nil {
		t.Fatal(err)
	}
	actionGit(t, repo, "add", ".")
	actionGit(t, repo, "commit", "-qm", "update")
	head := actionGit(t, repo, "rev-parse", "HEAD")
	blind, status := actionSummary(repo, base, head, "false")
	if status != 0 || strings.Contains(blind, "Version changes") {
		t.Fatalf("blind summary %q, status %d", blind, status)
	}
	counted, status := actionSummary(repo, base, head, "true")
	if status != 0 || !strings.Contains(counted, "1 transitive") || !strings.Contains(counted, "unknown transitive direction: 1") {
		t.Fatalf("counted summary %q, status %d", counted, status)
	}
}

func actionGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	ctx := context.Background()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_ALLOW_PROTOCOL=")
	out, err := cmd.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, exit.Stderr)
		}
		t.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out))
}
