package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/adapter/osv"
)

// The hook runs this test binary in a separate process with Git's index environment.
func TestPreCommitCLI(t *testing.T) {
	if os.Getenv("VEE_TEST_PRE_COMMIT") != "1" {
		t.Skip("hook subprocess only")
	}
	i := slices.Index(os.Args, "--")
	args := os.Args[i+1:]
	if i < 0 || len(args) < 2 || args[0] != "review" || args[1] != "--staged" {
		t.Fatal("missing staged review arguments")
	}
	client := &fakeOnlineOSVClient{}
	if os.Getenv("VEE_TEST_ADVISORY") == "1" {
		client.idsByTarget = map[osv.Target][]string{{Module: "example.org/lib", Version: "v1.2.0"}: {"OSV-NEW"}}
	}
	status := run(t.Context(), args, os.Stdout, os.Stderr, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC), client)
	fmt.Fprintf(os.Stderr, "test batches: %d\n", len(client.batches))
	for _, batch := range client.batches {
		for _, target := range batch {
			fmt.Fprintf(os.Stderr, "test lookup: %s@%s\n", target.Module, target.Version)
		}
	}
	os.Exit(status)
}

func TestPreCommitReview(t *testing.T) {
	for _, key := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES"} {
		if os.Getenv(key) != "" {
			t.Skipf("temporary repository requires %s unset", key)
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GOPRIVATE", "")
	t.Setenv("VEE_TEST_PRE_COMMIT", "1")
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("VEE_TEST_BINARY", binary)
	hooks := t.TempDir()
	const hook = `#!/bin/sh
# Model the preceding check's deletion-only skip without invoking Secretlint.
if git diff --cached --quiet --diff-filter=ACMRT; then
  echo "Secretlint skipped" >&2
fi
set -- review --staged --allow-osv
case "$VEE_TEST_APPROVAL" in
  before|both) set -- "$@" --allow-osv-target example.org/lib@v1.1.0 ;;
esac
if [ "$VEE_TEST_APPROVAL" = both ]; then
  set -- "$@" --allow-osv-target example.org/lib@v1.2.0
fi
"$VEE_TEST_BINARY" -test.run '^TestPreCommitCLI$' -- "$@"
status=$?
echo "vee exit $status" >&2
exit "$status"
`
	if err := os.WriteFile(filepath.Join(hooks, "pre-commit"), []byte(hook), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"retry", "advisory", "unrelated", "deletion"} {
		t.Run(name, func(t *testing.T) {
			initTestRepository(t)
			const manifest = "module example.org/project\n\ngo 1.27\n\nrequire example.org/lib "
			stageManifests(t, map[string]string{"go.mod": manifest + "v1.1.0\n"})
			writeFile(t, "notes", []byte("baseline\n"))
			testGit(t, "add", "notes")
			testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline at v1.1.0")
			writeFile(t, "notes", []byte("unstaged edit\n"))
			t.Setenv("VEE_TEST_ADVISORY", "0")
			switch name {
			case "unrelated":
				writeFile(t, "README.md", []byte("docs\n"))
				testGit(t, "add", "README.md")
			case "deletion":
				testGit(t, "rm", "go.mod")
			default:
				stageManifests(t, map[string]string{"go.mod": manifest + "v1.2.0\n"})
				writeFile(t, "go.mod", []byte("unstaged manifest\n"))
			}
			const before, after = "example.org/lib@v1.1.0", "example.org/lib@v1.2.0"
			switch name {
			case "retry":
				attemptCommit(t, hooks, "before", 3, "--allow-osv-target "+after, before)
				attemptCommit(t, hooks, "both", 0, "ALLOW", before, after)
			case "advisory":
				t.Setenv("VEE_TEST_ADVISORY", "1")
				attemptCommit(t, hooks, "both", 4, "OSV-NEW", before, after)
			case "unrelated":
				attemptCommit(t, hooks, "none", 0, "ALLOW")
			case "deletion":
				attemptCommit(t, hooks, "before", 0, "Secretlint skipped", before)
			}
		})
	}
}

func attemptCommit(t *testing.T, hooks, approval string, status int, want string, targets ...string) {
	t.Helper()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.CommandContext(t.Context(), "git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return string(out)
	}
	head, tree := git("rev-parse", "HEAD"), git("write-tree")
	edits := git("diff", "--no-ext-diff", "--no-textconv", "--binary")

	t.Setenv("VEE_TEST_APPROVAL", approval)
	cmd := exec.CommandContext(t.Context(), "git", "-c", "core.hooksPath="+hooks, "-c", "commit.gpgsign=false", "commit", "-qm", "review")
	data, err := cmd.CombinedOutput()
	output := string(data)
	var lookups []string
	for _, line := range strings.Split(output, "\n") {
		if target, ok := strings.CutPrefix(line, "test lookup: "); ok {
			lookups = append(lookups, target)
		}
	}
	batches := 0
	if len(targets) > 0 {
		batches = 1
	}
	if !slices.Equal(lookups, targets) || !strings.Contains(output, fmt.Sprintf("test batches: %d\n", batches)) {
		t.Fatalf("expected lookups %v, got %s", targets, output)
	}
	marker := fmt.Sprintf("vee exit %d\n", status)
	if !strings.Contains(output, marker) || strings.Count(output, "vee exit ") != 1 || !strings.Contains(output, want) {
		t.Fatalf("want %q and %q, got %s", marker, want, output)
	}
	t.Logf("vee exit %d, git exit %d, lookups %v", status, cmd.ProcessState.ExitCode(), lookups)
	if status == 0 {
		if err != nil || !strings.Contains(output, "ALLOW") || git("rev-parse", "HEAD") == head || git("rev-parse", "HEAD^{tree}") != tree {
			t.Fatalf("expected staged commit: %v %s", err, output)
		}
	} else {
		if cmd.ProcessState.ExitCode() != 1 || git("rev-parse", "HEAD") != head || git("write-tree") != tree || !strings.Contains(output, "BLOCK") {
			t.Fatalf("expected Git exit 1 with unchanged HEAD and index: %v %s", err, output)
		}
	}
	if git("diff", "--no-ext-diff", "--no-textconv", "--binary") != edits {
		t.Fatal("unstaged edits changed")
	}
}
