package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/review"
	"github.com/gkzz/vee/internal/staged"
)

func TestOnlineRecovery(t *testing.T) {
	testRepository(t)
	for _, tc := range []struct {
		name, private string
		approved      []string
		status        int
		reason        string
		sides         []string
	}{
		{"missing approvals", "", nil, 3, "target_not_authorized", []string{"before", "after"}},
		{"only after missing", "", []string{"v1.0.0"}, 3, "target_not_authorized", []string{"after"}},
		{"private", "example.org/*", []string{"v1.0.0", "v1.1.0"}, 3, "private_module", []string{"before", "after"}},
		{"supporting gaps only", "", []string{"v1.0.0", "v1.1.0"}, 0, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GOPRIVATE", tc.private)
			render := func(format string) string {
				t.Helper()
				var out bytes.Buffer
				args := []string{"review", "--staged", "--allow-osv", "--format", format}
				for _, v := range tc.approved {
					args = append(args, "--allow-osv-target", "example.org/lib@"+v)
				}
				client := &fakeOnlineOSVClient{}
				got := run(context.Background(), args, &out, &out, time.Now(), client)
				if got != tc.status || (tc.private != "" || len(tc.approved) == 0) && len(client.batches) != 0 {
					t.Fatalf("exit %d, requests %v: %s", got, client.batches, out.String())
				}
				return out.String()
			}
			raw, text := render("json"), render("text")
			var report struct {
				BlockingReasons []review.BlockingReason `json:"blocking_reasons"`
				Recovery        []struct {
					ChangeIndex           *int `json:"change_index"`
					Side, Reason, Message string
				}
			}
			if err := json.Unmarshal([]byte(raw), &report); err != nil {
				t.Fatal(err)
			}
			wantBlocks := []review.BlockingReason{}
			if tc.status != 0 {
				zero := 0
				wantBlocks = append(wantBlocks, review.BlockingReason{Code: "evidence_incomplete", Check: "vulnerability", ChangeIndex: &zero})
			}
			if !reflect.DeepEqual(report.BlockingReasons, wantBlocks) {
				t.Fatalf("unexpected blocking reasons: %s", raw)
			}
			if len(report.Recovery) != len(tc.sides) || strings.Contains(text, "Blocking reasons") != (tc.status == 3) {
				t.Fatalf("unexpected guidance: %s", text)
			}
			if !strings.Contains(text, "Required check") || !strings.Contains(text, "Supporting checks") {
				t.Fatalf("required and supporting checks are indistinguishable: %s", text)
			}
			if tc.private != "" && (strings.Contains(raw, "--allow-osv-target") || strings.Contains(text, "--allow-osv-target")) {
				t.Fatal("private target prompted for disclosure")
			}
			for i, step := range report.Recovery {
				if step.ChangeIndex == nil || *step.ChangeIndex != 0 || step.Side != tc.sides[i] || step.Reason != tc.reason || step.Message == "" || !strings.Contains(text, step.Message) {
					t.Fatalf("recovery = %+v, text = %s", step, text)
				}
				if tc.private == "" {
					version := map[string]string{"before": "v1.0.0", "after": "v1.1.0"}[step.Side]
					if !strings.Contains(step.Message, "--allow-osv-target example.org/lib@"+version) || !strings.Contains(step.Message, "api.osv.dev") {
						t.Fatal(step.Message)
					}
				}
			}
		})
	}
}

func TestOnlineRecoveryUnsupportedContext(t *testing.T) {
	for _, tc := range []struct {
		name, requirement, side string
		setup                   func(*testing.T) string
	}{
		{"addition", "require example.org/lib v1.0.0\n", "after", testAddedRepository},
		{"removal", "", "before", testRepository},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.setup(t)
			writeFile(t, "go.mod", []byte("module example.org/project\n\ngo 1.27\n\n"+tc.requirement+"exclude example.org/other v1.0.0\n"))
			testGit(t, "add", "go.mod")
			client := &fakeOnlineOSVClient{}
			var out bytes.Buffer
			status := run(t.Context(), []string{"review", "--staged", "--allow-osv", "--format", "json"}, &out, &out, time.Now(), client)
			var report review.Report
			if err := json.Unmarshal(out.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
			if status != 3 || report.Decision != "BLOCK" || len(client.batches) != 0 || len(report.Changes) != 1 {
				t.Fatalf("status %d, requests %v, report %+v", status, client.batches, report)
			}
			change := report.Changes[0]
			for _, coverage := range []*review.OSVCoverage{change.BeforeOSV, change.AfterOSV} {
				if coverage == nil || coverage.Status != "NotChecked" || coverage.Reason != "unsupported_target" {
					t.Fatalf("coverage changed: %+v", coverage)
				}
			}
			if len(report.Recovery) != 2 || report.Recovery[0].Reason != "unsupported_manifest_context" ||
				report.Recovery[1].Side != tc.side || report.Recovery[1].Reason != "unsupported_target" {
				t.Fatalf("unexpected guidance: %+v", report.Recovery)
			}
		})
	}
}

func TestOnlineRecoveryAmbiguousMoveWithoutTargetApproval(t *testing.T) {
	testRepository(t)
	t.Setenv("GOPRIVATE", "")
	const app = "module example.org/app\n"
	stageManifests(t, map[string]string{
		"old/go.mod":       app + "require example.org/lib v1.0.0\n",
		"duplicate/go.mod": app,
	})
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
	testGit(t, "rm", "old/go.mod")
	stageManifests(t, map[string]string{"new/go.mod": app + "require example.org/lib v1.1.0\n"})

	render := func(format string) string {
		t.Helper()
		client := &fakeOnlineOSVClient{}
		var out bytes.Buffer
		status := run(t.Context(), []string{"review", "--staged", "--allow-osv", "--format", format}, &out, &out, time.Now(), client)
		if status != 3 || len(client.batches) != 0 {
			t.Fatalf("%s: exit %d, requests %v: %s", format, status, client.batches, out.String())
		}
		return out.String()
	}
	var report review.Report
	if err := json.Unmarshal([]byte(render("json")), &report); err != nil {
		t.Fatal(err)
	}
	if report.Decision != "BLOCK" || len(report.Changes) != 2 || !slices.Contains(report.Reasons, staged.AmbiguousCorrespondence) {
		t.Fatalf("unexpected review: %+v", report)
	}
	_, guidance, _ := strings.Cut(render("text"), "Blocking reasons and next steps")
	if !strings.Contains(guidance, "Manifest correspondence ["+staged.AmbiguousCorrespondence+"]") || !strings.Contains(guidance, "[target_not_authorized]") {
		t.Fatalf("missing blocking reason: %s", guidance)
	}
	for i, change := range report.Changes {
		side, target := "before", "example.org/lib@v1.0.0"
		if change.Path == "new/go.mod" {
			side, target = "after", "example.org/lib@v1.1.0"
		} else if change.Path != "old/go.mod" {
			t.Fatalf("unexpected manifest: %s", change.Path)
		}
		if change.Result != "UNKNOWN" || change.Reason != staged.AmbiguousCorrespondence {
			t.Fatalf("unexpected comparison: %+v", change)
		}
		var ambiguity, approval bool
		for _, step := range report.Recovery {
			if step.ChangeIndex == nil || *step.ChangeIndex != i {
				continue
			}
			if step.Message == "" || !strings.Contains(guidance, step.Message) {
				t.Fatalf("missing terminal guidance for %+v: %s", step, guidance)
			}
			switch step.Reason {
			case staged.AmbiguousCorrespondence:
				ambiguity = true
			case "target_not_authorized":
				approval = step.Side == side && strings.Contains(step.Message, "--allow-osv-target "+target)
			}
		}
		if !ambiguity || !approval {
			t.Errorf("%s: missing recovery for ambiguous move or unapproved target: %+v", change.Path, report.Recovery)
		}
	}
}
