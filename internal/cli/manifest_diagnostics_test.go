package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestManifestDiagnosticInText(t *testing.T) {
	repo := testRepository(t)
	stageManifests(t, map[string]string{
		"old/go.mod":       "module example.org/app\n",
		"duplicate/go.mod": "module example.org/app\n",
	})
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
	testGit(t, "rm", "old/go.mod")
	stageManifests(t, map[string]string{"new/go.mod": "module example.org/app\n"})

	out, status := runManifestReview(t, repo, "text")
	if status != 3 {
		t.Fatalf("status %d, report %s", status, out)
	}
	for _, part := range []string{"unsupported_manifest_correspondence", "duplicate_module_identity", "example.org/app", "old/go.mod", "new/go.mod", "duplicate/go.mod"} {
		if !strings.Contains(out, part) {
			t.Errorf("missing %q in %s", part, out)
		}
	}
}

func TestReviewRejectsEmptyManifestModulePath(t *testing.T) {
	repo := testRepository(t)
	stageManifests(t, map[string]string{"old/go.mod": "module example.org/app\n"})
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
	testGit(t, "rm", "old/go.mod")
	stageManifests(t, map[string]string{"new/go.mod": "module \"\"\n"})

	var stdout, stderr bytes.Buffer
	args := []string{"review", "--staged", "--format", "json", "--evidence", filepath.Join(repo, "evidence.json")}
	status := Run(context.Background(), args, &stdout, &stderr, time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC))
	if status != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), `empty module path in "new/go.mod"`) {
		t.Fatalf("status %d, stdout %q, stderr %q", status, stdout.String(), stderr.String())
	}
}

func stageManifests(t *testing.T, manifests map[string]string) {
	t.Helper()
	for name, content := range manifests {
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		writeFile(t, name, []byte(content))
		testGit(t, "add", "--", name)
	}
}

func runManifestReview(t *testing.T, repo, format string) (string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	status := Run(context.Background(), []string{"review", "--staged", "--format", format, "--evidence", filepath.Join(repo, "evidence.json")}, &stdout, &stderr, now)
	if stderr.Len() != 0 {
		t.Fatalf("review status %d: %s", status, stderr.String())
	}
	return stdout.String(), status
}
