package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/review"
	"github.com/gkzz/vee/internal/staged"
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

func TestAmbiguousManifestEvidenceDiagnostics(t *testing.T) {
	repo := testRepository(t)
	const app = "module example.org/app\n"
	const req = "require example.org/lib "
	stageManifests(t, map[string]string{"old/go.mod": app + req + "v1.0.0\n", "duplicate/go.mod": app})
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
	testGit(t, "rm", "old/go.mod")
	stageManifests(t, map[string]string{"new/go.mod": app + req + "v1.1.0\n"})

	fresh := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	stale := fresh.AddDate(0, 0, -31)
	for _, tc := range []struct {
		name, provider, beforeReason, afterReason string
		datasetUpdated                            *time.Time
		missingBaseline, missingTarget, finding   bool
	}{
		{name: "clean observations", provider: "1", datasetUpdated: &fresh},
		{name: "stale dataset", provider: "1", datasetUpdated: &stale, beforeReason: "dataset_stale", afterReason: "dataset_stale", finding: true},
		{name: "unknown dataset freshness", provider: "1", beforeReason: "dataset_freshness_unknown", afterReason: "dataset_freshness_unknown"},
		{name: "unknown provider", datasetUpdated: &fresh, beforeReason: "provider_version_unknown", afterReason: "provider_version_unknown"},
		{name: "missing baseline", provider: "1", datasetUpdated: &fresh, missingBaseline: true, beforeReason: "observation_missing", finding: true},
		{name: "missing target", provider: "1", datasetUpdated: &fresh, missingTarget: true, afterReason: "observation_missing"},
		{name: "advisory at target", provider: "1", datasetUpdated: &fresh, finding: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			targets := []evidence.Observation{}
			if !tc.missingBaseline {
				targets = append(targets, evidence.Observation{Module: "example.org/lib", Version: "v1.0.0", Findings: []evidence.Finding{}})
			}
			if !tc.missingTarget {
				findings := []evidence.Finding{}
				if tc.finding {
					findings = append(findings, evidence.Finding{ID: "EXAMPLE-NEW"})
				}
				targets = append(targets, evidence.Observation{Module: "example.org/lib", Version: "v1.1.0", Findings: findings})
			}
			writeJSON(t, filepath.Join(repo, "evidence.json"), evidence.Snapshot{
				Schema: 1, Targets: targets,
				Provenance: evidence.Provenance{
					Source: "fixture", Dataset: "fixture", GeneratedAt: fresh,
					ProviderVersion: tc.provider, DatasetUpdatedAt: tc.datasetUpdated,
				},
			})

			out, status := runManifestReview(t, repo, "json")
			var got review.Report
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatal(err)
			}
			if status != 3 || got.Decision != "BLOCK" || len(got.Changes) != 2 {
				t.Fatalf("status %d, report %s", status, out)
			}
			zero, one := 0, 1
			wantBlocks := []review.BlockingReason{
				{Code: "unsupported_scope"},
				{Code: "unsupported_scope", ChangeIndex: &zero},
				{Code: "unsupported_scope", ChangeIndex: &one},
			}
			if !reflect.DeepEqual(got.BlockingReasons, wantBlocks) {
				t.Fatalf("unexpected scope reasons: %s", out)
			}
			wantReason := map[string]string{"old/go.mod": tc.beforeReason, "new/go.mod": tc.afterReason}
			for _, item := range got.Changes {
				reason, ok := wantReason[item.Path]
				if !ok || item.Result != "UNKNOWN" || item.Reason != staged.AmbiguousCorrespondence ||
					item.EvidenceReason != reason || len(item.Introduced)+len(item.Resolved) != 0 {
					t.Errorf("change = %+v, want evidence reason %q and unclassified transitions", item, reason)
				}
				delete(wantReason, item.Path)
				wantFinding := item.Path == "new/go.mod" && tc.finding && tc.afterReason == ""
				found := len(item.AfterFindings) == 1 && item.AfterFindings[0].ID == "EXAMPLE-NEW"
				if found != wantFinding || (!wantFinding && len(item.AfterFindings) != 0) {
					t.Errorf("%s target findings = %+v", item.Path, item.AfterFindings)
				}
			}

			out, status = runManifestReview(t, repo, "text")
			if status != 3 {
				t.Fatalf("text status %d, report %s", status, out)
			}
			for _, reason := range []string{tc.beforeReason, tc.afterReason} {
				if reason != "" && !strings.Contains(out, "  Evidence ("+reason+")") {
					t.Errorf("missing evidence reason %q in %s", reason, out)
				}
			}
		})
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
