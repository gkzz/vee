package cli

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/compare"
	"github.com/gkzz/vee/internal/diff"
	"github.com/gkzz/vee/internal/report"
	"github.com/gkzz/vee/internal/staged"
)

func TestV6SnapshotReplay(t *testing.T) {
	for _, mode := range []string{"staged", "revision"} {
		t.Run(mode, func(t *testing.T) {
			initTestRepository(t)
			writeFile(t, ".veerc.json", []byte(`{"managers":{"mise":{"minVersion":{"enabled":true}}}}`))
			writeFile(t, "mise.toml", []byte("min_version = \"1.0.0\"\n"))
			testGit(t, "add", ".")
			commitRevision(t, "base")
			base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
			writeFile(t, "mise.toml", []byte(`min_version = "2.0.0"
[tasks."build:web".tools]
node = "22"
bad = ["1"]
[tasks.test]
tools = false
`))
			writeFile(t, ".veerc.json", []byte("{}"))
			testGit(t, "add", ".")
			opts := diff.Options{MiseTaskTools: true}
			var changes staged.Changes
			var err error
			if mode == "revision" {
				commitRevision(t, "head")
				changes, err = staged.ReadRevisionChanges(t.Context(), base, "HEAD", opts, resolveSettings)
			} else {
				changes, err = staged.ReadChanges(t.Context(), opts, resolveSettings)
			}
			if err != nil {
				t.Fatal(err)
			}
			r := compare.BuildV6(changes.Result)
			encoded, err := r.JSONV6()
			if err != nil {
				t.Fatal(err)
			}
			if issue := changes.RevalidationIssue(); issue != "" {
				t.Fatal(issue)
			}
			replay, err := report.ReadV6([]byte(encoded))
			if err != nil {
				t.Fatal(err)
			}
			if replay.Complete || len(replay.Changes) != 2 || len(replay.Diagnostics) != 2 {
				t.Fatal(encoded)
			}
			first, second := replay.Diagnostics[0].Context, replay.Diagnostics[1].Context
			if first.Task == nil || *first.Task != "build:web" || first.DepName == nil || *first.DepName != "bad" || second.Task == nil || *second.Task != "test" || second.DepName != nil {
				t.Fatal(encoded)
			}
			var out, diag bytes.Buffer
			exit := runShowWithReader([]string{"-"}, strings.NewReader(encoded), &out, &diag, report.ReadV6)
			if exit != 1 || out.String() != r.Text() || !strings.Contains(out.String(), "mise.minimum") || strings.Contains(out.String(), "changed requirement") || strings.Count(diag.String(), "mise.toml: ") != 2 {
				t.Fatalf("exit %d: %s %s", exit, out.String(), diag.String())
			}
		})
	}
}

// Custom managers currently require text output. Replace the rejection checks
// with scope and replay tests when v6 supports them (issue #366, proposal #411).
func TestV6CustomManagersUseTextAndRejectJSON(t *testing.T) {
	pattern := `version: (?P<version>[0-9]+)`
	settings := customManagerSettings(customManagerEntry(false, "versions", pattern))
	for _, mode := range []string{"staged", "revision"} {
		source := "staged"
		if mode == "revision" {
			source = "committed"
		}
		wantDiag := "Cannot compare " + source + " dependency declarations: invalid .veerc.json: custom managers require text output. Run without --json.\n"
		for _, tc := range []struct {
			name        string
			before      []byte
			after       []byte
			want, avoid []string
		}{
			{
				name:   "empty",
				before: []byte("release: 1\n"),
				after:  []byte("release: 2\n"),
				want:   []string{"No dependency changes."},
				avoid:  []string{`custom manager "versions" (regex)`, "custom manager result", "Comparison incomplete"},
			},
			{
				name:   "confirmed",
				before: []byte("version: 1\n"),
				after:  []byte("version: 2\n"),
				want:   []string{`custom manager "versions" (regex)`, `before: "1" × 1`, `after: "2" × 1`, "1 custom manager result"},
				avoid:  []string{"No dependency changes.", "Comparison incomplete"},
			},
		} {
			for _, cfg := range []struct {
				name, compared string
			}{
				{name: "both", compared: settings},
				{name: "baseline-only", compared: "{}"},
			} {
				t.Run(mode+"/"+tc.name+"/"+cfg.name, func(t *testing.T) {
					diffArgs := prepareV6CustomDiff(t, mode, settings, cfg.compared, tc.before, tc.after)
					var out, diag bytes.Buffer
					if code := runDiffWithFormat(t.Context(), diffArgs, &out, &diag, true); code != 0 || diag.Len() != 0 {
						t.Fatalf("v6 text exit %d, stderr empty: %t", code, diag.Len() == 0)
					}
					if !strings.HasPrefix(out.String(), "Enabled checks: ") {
						t.Error("missing v6 scope")
					}
					for _, want := range tc.want {
						if !strings.Contains(out.String(), want) {
							t.Errorf("v6 text is missing %q", want)
						}
					}

					for _, avoid := range tc.avoid {
						if strings.Contains(out.String(), avoid) {
							t.Errorf("v6 text unexpectedly contains %q", avoid)
						}
					}

					var jsonOut, jsonDiag bytes.Buffer
					if code := runDiffWithFormat(t.Context(), append(diffArgs, "--json"), &jsonOut, &jsonDiag, true); code != 1 || jsonOut.Len() != 0 || jsonDiag.String() != wantDiag {
						t.Fatalf("v6 JSON exit %d; stdout empty: %t; rejection diagnostic matches expected: %t", code, jsonOut.Len() == 0, jsonDiag.String() == wantDiag)
					}
				})
			}
		}
	}
}

func TestV6CustomManagerComparedOnly(t *testing.T) {
	settings := customManagerSettings(customManagerEntry(false, "versions", `version: (?P<version>[0-9]+)`))
	for _, mode := range []string{"staged", "revision"} {
		t.Run(mode, func(t *testing.T) {
			args := prepareV6CustomDiff(t, mode, "{}", settings, []byte("version: 1\n"), []byte("version: 2\n"))
			var out, diag bytes.Buffer
			if code := runDiffWithFormat(t.Context(), args, &out, &diag, true); code != 0 || diag.Len() != 0 {
				t.Fatalf("v6 text exit %d, stderr empty: %t", code, diag.Len() == 0)
			}
			if !strings.HasPrefix(out.String(), "Enabled checks: ") || !strings.Contains(out.String(), "No dependency changes.") {
				t.Error("expected enabled checks and an empty comparison")
			}
			for _, avoid := range []string{`custom manager "versions" (regex)`, "custom manager result", "Comparison incomplete"} {
				if strings.Contains(out.String(), avoid) {
					t.Errorf("v6 text unexpectedly contains %q", avoid)
				}
			}
			var data, stderr bytes.Buffer
			if code := runDiffWithFormat(t.Context(), append(args, "--json"), &data, &stderr, true); code != 0 || stderr.Len() != 0 {
				t.Fatalf("v6 JSON exit %d, stderr empty: %t", code, stderr.Len() == 0)
			}
			r, err := report.ReadV6(data.Bytes())
			if err != nil {
				t.Fatal("expected valid v6 JSON")
			}
			if !r.Complete || len(r.Diagnostics) != 0 || len(r.Changes) != 0 || r.Custom != nil || r.MiseLock != nil || len(r.MisePairs) != 0 {
				t.Fatal("expected a complete report without findings")
			}
			if r.Replay == nil || r.Replay.LockMode != "" {
				t.Fatal("expected default scope without lock checks")
			}
			enabled := slices.Clone(r.Replay.Enabled)
			slices.Sort(enabled)
			if !slices.Equal(enabled, []string{"gomod.requirements", "mise.tools", "npm.dependencies"}) {
				t.Error("expected only the three default checks")
			}
			if out.String() != r.Text() {
				t.Error("replayed text differs from direct output")
			}
		})
	}
}

func prepareV6CustomDiff(t *testing.T, mode, baseline, compared string, before, after []byte) []string {
	t.Helper()
	args := prepareCustomManagerSnapshots(t, mode, baseline, before, nil)
	writeFile(t, ".veerc.json", []byte(compared))
	writeFile(t, ".github/workflows/ci.yml", after)
	testGit(t, "add", ".veerc.json", ".github/workflows/ci.yml")
	if mode == "revision" {
		commitRevision(t, "update workflow and settings")
	}
	return args[1:]
}
