package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gkzz/vee/research/pnpm/summary/internal/graph"
)

const historyLock = `lockfileVersion: '9.0'
importers:
  .:
    dependencies:
      tool:
        version: 1.0.0
snapshots:
  tool@1.0.0: {}
`

func historyGit(t *testing.T, repo string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func historyRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	historyGit(t, repo, "init", "-q")
	historyGit(t, repo, "config", "user.name", "History Test")
	historyGit(t, repo, "config", "user.email", "history@example.invalid")
	return repo
}

func historyCommit(t *testing.T, repo, content, subject string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, "pnpm-lock.yaml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	historyGit(t, repo, "add", "pnpm-lock.yaml")
	historyGit(t, repo, "commit", "-qm", subject)
	return historyGit(t, repo, "rev-parse", "HEAD")
}

func TestHistoryReportsVersions(t *testing.T) {
	repo := historyRepo(t)
	first := strings.Replace(historyLock, "version: 1.0.0", "version: 1.1.0", 1)
	first = strings.Replace(first, "tool@1.0.0", "tool@1.1.0", 1)
	second := strings.Replace(first, "version: 1.1.0", "version: 1.2.0", 1)
	second = strings.Replace(second, "tool@1.1.0", "tool@1.2.0", 1)
	base := historyCommit(t, repo, historyLock, "initial")
	historyCommit(t, repo, first, "tool 1.1.0")
	head := historyCommit(t, repo, second, "tool 1.2.0")
	current, err := graph.Parse([]byte(second), graph.Options{})
	if err != nil {
		t.Fatal(err)
	}
	report := history(context.Background(), repo, head, current)
	if len(report.Entries) != 2 || report.Entries[0].Subject != "tool 1.2.0" || report.Entries[1].Subject != "tool 1.1.0" {
		t.Fatalf("unexpected entries: %#v", report.Entries)
	}
	if len(report.Gaps) != 0 || len(report.Boundaries) != 1 || report.Boundaries[0].Reason != "root commit" {
		t.Fatalf("unexpected coverage: %#v", report)
	}
	if report.Entries[0].Changes[0].Name != "tool" || report.Entries[0].Changes[0].Before.([]string)[0] != "1.1.0" {
		t.Fatalf("unexpected version change: %#v", report.Entries[0].Changes)
	}
	if base == head {
		t.Fatal("fixture commits were not distinct")
	}
}

func TestHistoryTreatsInitialLockfileAsBoundary(t *testing.T) {
	repo := historyRepo(t)
	historyGit(t, repo, "commit", "--allow-empty", "-qm", "root without lockfile")
	head := historyCommit(t, repo, historyLock, "add lockfile")
	current, err := graph.Parse([]byte(historyLock), graph.Options{})
	if err != nil {
		t.Fatal(err)
	}
	report := history(context.Background(), repo, head, current)
	if len(report.Entries) != 0 || len(report.Gaps) != 0 || len(report.Boundaries) != 1 || report.Boundaries[0].Reason != "lockfile added" {
		t.Fatalf("unexpected report: %#v", report)
	}
}

func TestHistoryRejectsIncompleteCurrentGraph(t *testing.T) {
	report := history(context.Background(), t.TempDir(), "bad", nil)
	if len(report.Entries) != 0 || len(report.Boundaries) != 0 || len(report.Gaps) != 1 || report.Gaps[0] != "history unavailable or incomplete graph" {
		t.Fatalf("unexpected report: %#v", report)
	}
}
