package cli

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"os"
	"testing"
	"time"
)

// These fixtures retain only the changed requirements from the garage-ui
// trial in docs/research/dependency-workflow.md (8f81c7f to 7df74cd).
//
//go:embed testdata/garage-ui/before.mod
var garageBefore []byte

//go:embed testdata/garage-ui/after.mod
var garageAfter []byte

func TestGarageUIDependencyUpdateOfflineFixture(t *testing.T) {
	initTestRepository(t)
	t.Setenv("GIT_ALLOW_PROTOCOL", "")
	t.Setenv("GIT_NO_LAZY_FETCH", "1")
	if err := os.Mkdir("backend", 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, "backend/go.mod", garageBefore)
	testGit(t, "add", "backend/go.mod")
	commitRevision(t, "garage-ui parent")
	testGit(t, "branch", "-M", "main")
	testGit(t, "checkout", "-b", "update")
	writeFile(t, "backend/go.mod", garageAfter)
	testGit(t, "add", "backend/go.mod")

	var output, diagnostics bytes.Buffer
	status := Run(t.Context(), []string{"diff", "--staged", "--format", "json"}, &output, &diagnostics, time.Time{})
	if status != 0 || diagnostics.Len() != 0 {
		t.Fatalf("staged comparison: exit %d, stderr %q", status, diagnostics.String())
	}
	var report diffReport
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	counts := map[diffKind]int{}
	circlCount := 0
	for _, change := range report.Changes {
		counts[change.Kind]++
		if change.Name == "github.com/cloudflare/circl" {
			circlCount++
			if change.Kind != "downgrade" || change.Before == nil || *change.Before != "v1.6.2" ||
				change.After == nil || *change.After != "v1.6.1" {
				row, _ := json.Marshal(change)
				t.Fatalf("expected circl downgrade from v1.6.2 to v1.6.1, got %s", row)
			}
		}
	}
	if circlCount != 1 {
		t.Fatalf("got %d circl changes, want 1", circlCount)
	}
	if !report.Complete || len(report.Diagnostics) != 0 || len(report.Changes) != 32 ||
		counts["upgrade"] != 15 || counts["downgrade"] != 6 ||
		counts["added"] != 4 || counts["removed"] != 7 {
		t.Fatalf("garage-ui comparison: complete %v, diagnostics %v, counts %v", report.Complete, report.Diagnostics, counts)
	}
	commitRevision(t, "garage-ui update")
	checkRevisionDiff(t, []string{"diff", "main...HEAD", "--format", "json"}, 0, output.String(), "")
}
