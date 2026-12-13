package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/review"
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
				Recovery []struct {
					ChangeIndex           *int `json:"change_index"`
					Side, Reason, Message string
				}
			}
			if err := json.Unmarshal([]byte(raw), &report); err != nil {
				t.Fatal(err)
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
