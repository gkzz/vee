package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gkzz/vee/internal/adapter/osv"
	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/review"
	"golang.org/x/mod/module"
)

func TestLiveOSVReview(t *testing.T) {
	if os.Getenv("VEE_LIVE_OSV") != "1" {
		t.Skip("set VEE_LIVE_OSV=1 to send public fixture coordinates to api.osv.dev")
	}
	for _, key := range []string{
		"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR",
		"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES",
	} {
		if os.Getenv(key) != "" {
			t.Fatalf("unset %s before running the temporary repository test", key)
		}
	}
	binary := filepath.Join(t.TempDir(), "vee")
	if out, err := exec.Command("go", "build", "-o", binary, "../../cmd/vee").CombinedOutput(); err != nil {
		t.Fatalf("build vee: %v: %s", err, out)
	}
	const protobuf = "github.com/gogo/protobuf"
	const jwt = "github.com/golang-jwt/jwt/v4"
	for _, tc := range []struct {
		name, module, before, after string
		exclusion                   string
		code                        int
		decision, result            string
	}{
		{"unapproved", protobuf, "v1.3.1", "v1.3.2", "target_not_authorized", 3, "BLOCK", "UNKNOWN"},
		{"private", protobuf, "v1.3.1", "v1.3.2", "private_module", 3, "BLOCK", "UNKNOWN"},
		{"introduced", protobuf, "v1.3.2", "v1.3.1", "", 4, "BLOCK", "FAIL"},
		{"resolved", protobuf, "v1.3.1", "v1.3.2", "", 0, "ALLOW", "PASS"},
		{"aliases", jwt, "v4.5.0", "v4.5.1", "", 0, "ALLOW", "PASS"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			private := os.Getenv("GOPRIVATE")
			if tc.exclusion == "private_module" {
				t.Setenv("GOPRIVATE", private+","+tc.module)
			} else if module.MatchPrefixPatterns(private, tc.module) {
				t.Skipf("GOPRIVATE excludes public fixture %s", tc.module)
			}
			t.Chdir(t.TempDir())
			testGit(t, "init", "-q")
			stage := func(version string) {
				writeFile(t, "go.mod", []byte("module example.org/fixture\n\ngo 1.26\n\nrequire "+tc.module+" "+version+"\n"))
				testGit(t, "add", "go.mod")
			}
			stage(tc.before)
			testGit(t, "-c", "user.name=vee", "-c", "user.email=vee@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
			stage(tc.after)
			args := []string{"review", "--staged", "--allow-osv", "--format", "json"}
			if tc.exclusion != "target_not_authorized" {
				for _, version := range []string{tc.before, tc.after} {
					args = append(args, "--allow-osv-target", tc.module+"@"+version)
				}
			}
			cmd := exec.CommandContext(t.Context(), binary, args...)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.code {
				t.Fatalf("want exit %d, got %v: %s\n%s", tc.code, err, stderr.String(), out)
			}
			var report review.Report
			if err := json.Unmarshal(out, &report); err != nil {
				t.Fatal(err)
			}
			batch := report.OnlineOSV
			if batch == nil || report.Decision != tc.decision || len(report.Changes) != 1 {
				t.Fatalf("unexpected report: %s", out)
			}
			change := report.Changes[0]
			b, a := change.BeforeOSV, change.AfterOSV
			if change.Result != tc.result || b == nil || a == nil {
				t.Fatalf("unexpected change: %s", out)
			}
			if tc.exclusion != "" {
				if len(batch.Targets) != 0 || b.Status != "NotChecked" || a.Status != "NotChecked" || b.Reason != tc.exclusion || a.Reason != tc.exclusion {
					t.Fatalf("unexpected exclusion: %s", out)
				}
				return
			}
			want := []osv.Target{{Module: tc.module, Version: tc.before}, {Module: tc.module, Version: tc.after}}
			if !slices.Equal(batch.Targets, want) || b.Status != "Complete" || a.Status != "Complete" || b.Query == nil || *b.Query != 0 || a.Query == nil || *a.Query != 1 {
				t.Fatalf("unexpected coverage: %s", out)
			}
			if tc.module == protobuf {
				affected, control, delta := change.BeforeFindings, change.AfterFindings, change.Resolved
				if tc.code == 4 {
					affected, control, delta = change.AfterFindings, change.BeforeFindings, change.Introduced
				}
				matches := func(f evidence.Finding) bool { return f.ID == "GO-2021-0053" }
				if !slices.ContainsFunc(affected, matches) || slices.ContainsFunc(control, matches) || !slices.ContainsFunc(delta, matches) {
					t.Fatalf("unexpected protobuf findings: %s", out)
				}
				return
			}
			checkLiveAliases(t, batch, change)
		})
	}
}

// Several advisory IDs for the same CVE must yield one resolved identity.
func checkLiveAliases(t *testing.T, batch *review.OSVReview, change review.Change) {
	t.Helper()
	const cve = "CVE-2024-51744"
	ids := make(map[string]bool)
	for _, record := range batch.IdentityEvidence {
		if slices.Contains(record.Aliases, cve) && slices.Contains(change.OSVIdentityIDs, record.ID) && !record.ObservedAt.IsZero() {
			ids[record.ID] = true
		}
	}
	if len(ids) < 2 {
		t.Fatalf("expected multiple IDs for %s, got %+v", cve, batch.IdentityEvidence)
	}
	var resolved int
	for _, finding := range change.Resolved {
		if ids[finding.ID] {
			resolved++
		}
	}
	for id := range ids {
		matches := func(f evidence.Finding) bool { return f.ID == id }
		if !slices.ContainsFunc(change.BeforeFindings, matches) {
			t.Fatalf("missing %s in Before findings", id)
		}
		if slices.ContainsFunc(change.AfterFindings, matches) || slices.ContainsFunc(change.StillReported, matches) {
			t.Fatalf("resolved ID %s for %s remains in After or StillReported", id, cve)
		}
	}
	if resolved != 1 || len(change.StillReported) == 0 {
		t.Fatalf("expected one resolved identity for %s and persistent findings, got %+v, evidence %+v", cve, change, batch.IdentityEvidence)
	}
}
