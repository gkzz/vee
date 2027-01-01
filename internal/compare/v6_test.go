package compare

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/diff"
	"github.com/gkzz/vee/internal/report"
)

func TestBuildV6EffectiveScope(t *testing.T) {
	for _, tasks := range []bool{false, true} {
		for _, minimum := range []bool{false, true} {
			for _, mode := range []string{"", "fixed", "expanded", "directories"} {
				opts := diff.Options{MiseTaskTools: tasks, MiseMinVersion: minimum, MiseLock: mode == "fixed", MiseLockExpanded: mode == "expanded" || mode == "directories"}
				if mode == "directories" {
					opts.MiseLockDirs = []string{"apps/web"}
				}
				result, err := opts.Compare(nil, nil, nil, nil)
				if err != nil {
					t.Fatal(err)
				}
				if result.MiseMinVersion != minimum {
					t.Errorf("lost minimum option: %+v", opts)
				}
				r := BuildV6(result)
				if r.Replay == nil {
					t.Fatalf("missing scope: %+v", opts)
				}
				output, err := r.JSONV6()
				if err != nil {
					t.Fatal(err)
				}
				replay, err := report.ReadV6([]byte(output))
				if err != nil {
					t.Fatal(err)
				}
				wantMode := mode
				if mode == "directories" {
					wantMode = "expanded"
				}
				checks := replay.Replay.Enabled
				if slices.Contains(checks, "mise.minimum") != minimum || slices.Contains(checks, "mise.task-tools") != tasks || slices.Contains(checks, "mise.lockfile") != (mode != "") || replay.Replay.LockMode != wantMode || !slices.Equal(replay.MiseLockDirs, opts.MiseLockDirs) || r.Text() != replay.Text() {
					t.Fatalf("wrong scope for %+v: %s", opts, output)
				}
			}
		}
	}
}

func TestV6LockGroups(t *testing.T) {
	const config = ".config/mise/config.toml"
	const lock = "lockfile_version=1\n[[tools.node]]\nbackend='core:node'\nspecifiers=['22']\nversion="
	for _, expanded := range []bool{false, true} {
		for _, blocked := range []bool{false, true} {
			opts := diff.Options{MiseLock: !expanded, MiseLockExpanded: expanded}
			inventory := func(value, version string) diff.Inventory {
				return diff.Inventory{config: {ID: value, Regular: true}, diff.MiseLockPath: {ID: lock + version, Regular: true}}
			}
			before := inventory("tools.node='22'", "'22.0.1'")
			after := inventory("tools.node='22'", "'22.0.2'")
			if blocked {
				after[config] = diff.Entry{ID: "tools.node=['22']", Regular: true}
			}
			result, err := opts.Compare(before, after, []string{config, diff.MiseLockPath}, func(id string) (string, error) { return id, nil })
			if err != nil {
				t.Fatal(err)
			}
			legacy := Build(result)
			r := BuildV6(result)
			output, err := r.JSONV6()
			if err != nil {
				t.Fatal(err)
			}
			replay, err := report.ReadV6([]byte(output))
			if err != nil || r.Text() != replay.Text() {
				t.Fatalf("replay mismatch: %v", err)
			}
			if blocked {
				if replay.Complete || len(legacy.Diagnostics) != 1 || len(replay.Diagnostics) != 2 || replay.Diagnostics[1].Code != "miseLockIncomplete" || replay.Diagnostics[1].PackageFile != diff.MiseLockPath {
					t.Fatal(output)
				}
			} else if !replay.Complete || len(replay.Changes) != 0 || !strings.Contains(replay.Text(), "1 tool update") {
				t.Fatal(output)
			}
		}
	}
}

func TestV6ReferenceDiagnostics(t *testing.T) {
	for _, tc := range []struct{ file, code, check string }{
		{".github/workflows/check.yml", "workflowUnreadable", "github-actions.step"},
		{".github/workflows/check.yml", "workflowReferenceUnsupported", "github-actions.step"},
		{"app/Dockerfile", "dockerfileImageUnsupported", "dockerfile.base-image"},
		{".github/workflows/check.yml", "nonRegularManifest", "github-actions.step"},
		{".github/workflows/check.yaml", "manifestAbsenceUnverified", "github-actions.step"},
		{"Dockerfile", "nonRegularManifest", "dockerfile.base-image"},
		{"app/Dockerfile.prod", "manifestAbsenceUnverified", "dockerfile.base-image"},
		{".github/workflows/check.yml", "futureDiagnostic", "github-actions.step"},
		{"Dockerfile.dev", "futureDiagnostic", "dockerfile.base-image"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			result := diff.Result{ComparisonIssues: map[string][]diff.ComparisonIssue{tc.file: {{Code: tc.code, Message: "Cannot compare reference."}}}}
			if output, err := BuildV6(result).JSONV6(); err == nil || output != "" {
				t.Fatal("diagnostic enabled a disabled check")
			}
			result.GitHubActions = tc.check == "github-actions.step"
			result.Dockerfile = tc.check == "dockerfile.base-image"
			issue := &result.ComparisonIssues[tc.file][0]
			if tc.code == "workflowReferenceUnsupported" {
				issue.JobID = "lint"
			}
			if tc.code == "dockerfileImageUnsupported" {
				issue.Stage = "builder"
			}
			r := BuildV6(result)
			output, err := r.JSONV6()
			if err != nil {
				t.Fatal(err)
			}
			replay, err := report.ReadV6([]byte(output))
			if err != nil || replay.Complete || len(replay.Diagnostics) != 1 || replay.Diagnostics[0].Context.Check != tc.check {
				t.Fatalf("invalid replay: %s %v", output, err)
			}
			ctx := replay.Diagnostics[0].Context
			if ctx.JobID != issue.JobID || ctx.Stage != issue.Stage {
				t.Fatalf("lost diagnostic identity: %s", output)
			}
		})
	}
}

func TestV6BlockedLockDiagnosticOrder(t *testing.T) {
	const config = "apps/web/mise.toml"
	const lock = "apps/web/mise.lock"
	opts := diff.Options{MiseLockExpanded: true, MiseLockDirs: []string{"apps/web"}}
	after := diff.Inventory{config: {Regular: false}, lock: {ID: "lock", Regular: true}}
	result, err := opts.Compare(nil, after, []string{config, lock}, func(id string) (string, error) { return id, nil })
	if err != nil {
		t.Fatal(err)
	}
	r := BuildV6(result)
	output, err := r.JSONV6()
	if err != nil {
		t.Fatal(err)
	}
	replay, err := report.ReadV6([]byte(output))
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range []report.Report{r, replay} {
		if len(got.Diagnostics) != 2 || got.Diagnostics[0].PackageFile != lock || got.Diagnostics[1].PackageFile != config {
			t.Fatalf("diagnostics out of path order: %+v", got.Diagnostics)
		}
	}
}

func TestV6BlockedOverlappingManifest(t *testing.T) {
	const file = ".github/workflows/Dockerfile.yaml"
	for _, before := range []diff.Inventory{{file: {}}, {".github": {}}} {
		result, err := (diff.Options{GitHubActions: true, Dockerfile: true}).Compare(before, diff.Inventory{file: {Regular: true, ID: "blob"}}, []string{file}, nil)
		if err != nil {
			t.Fatal(err)
		}
		data, err := BuildV6(result).JSONV6()
		if err != nil {
			t.Fatal(err)
		}
		r, err := report.ReadV6([]byte(data))
		if err != nil || len(r.Diagnostics) != 2 || r.Diagnostics[0].Context.Check != "github-actions.step" || r.Diagnostics[1].Context.Check != "dockerfile.base-image" {
			t.Fatalf("missing ownership: %v %s", err, data)
		}
	}
}

func TestCustomV6CanonicalOrder(t *testing.T) {
	input := diff.Result{CustomNames: []string{"a", "b"}, Custom: []diff.CustomChange{
		{Path: "z", Name: "a", After: map[string]int{"v": 1}},
		{Path: "x", Name: "b", After: map[string]int{"v": 2}},
		{Path: "x", Name: "a", After: map[string]int{"v": 3}},
	}}
	data, err := BuildV6(input).JSONV6()
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(input.Custom)
	if reversed, err := BuildV6(input).JSONV6(); err != nil || data != reversed {
		t.Fatalf("unstable output: %v", err)
	}
	saved, err := report.ReadV6([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range saved.Custom.Changes {
		if c.Path != input.Custom[i].Path || c.Name != input.Custom[i].Name {
			t.Fatal("unexpected order")
		}
	}
	var doc map[string]json.RawMessage
	var rows []json.RawMessage
	if json.Unmarshal([]byte(data), &doc) != nil || json.Unmarshal(doc["customChanges"], &rows) != nil || len(rows) != 3 {
		t.Fatal("missing records")
	}
	for i := range 2 {
		rows[i], rows[i+1] = rows[i+1], rows[i]
		doc["customChanges"], err = json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		invalid, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := report.ReadV6(invalid); err == nil {
			t.Fatal("accepted noncanonical order")
		}
		rows[i], rows[i+1] = rows[i+1], rows[i]
	}
}
