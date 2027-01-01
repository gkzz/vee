package cli

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/report"
)

type v6ReplayCase struct {
	fixture       string
	complete      bool
	changes       int
	groupUpdates  int
	checks        string
	text          []string
	diagnostics   []string
	invalidReason string
}

// Keep one explicit expectation for every v6 contract fixture. The same
// checked result must replay from a file and stdin without consulting Git.
var v6ReplayCases = []v6ReplayCase{
	{fixture: "complete/defaults.json", complete: true, changes: 0, groupUpdates: 0, checks: "gomod.requirements, npm.dependencies, mise.tools", text: []string{"No dependency changes."}},
	{fixture: "complete/directories-empty.json", complete: true, changes: 0, groupUpdates: 0, checks: "gomod.requirements, npm.dependencies, mise.tools, mise.lockfile", text: []string{"Selected mise lock directories: \"apps/web\"", "No dependency changes."}},
	{fixture: "complete/expanded-empty.json", complete: true, changes: 0, groupUpdates: 0, checks: "gomod.requirements, npm.dependencies, mise.tools, mise.lockfile", text: []string{"No dependency changes."}},
	{fixture: "complete/fixed.json", complete: true, changes: 0, groupUpdates: 1, checks: "gomod.requirements, npm.dependencies, mise.tools, mise.lockfile", text: []string{".config/mise/mise.lock", "tools:example", "requested  1 (unchanged)", "locked     1.1.0 → 1.2.0", "1 tool update"}},
	{fixture: "complete/image-empty.json", complete: true, changes: 0, groupUpdates: 0, checks: "gomod.requirements, npm.dependencies, mise.tools, dockerfile.base-image", text: []string{"No dependency changes."}},
	{fixture: "complete/image.json", complete: true, changes: 1, groupUpdates: 0, checks: "gomod.requirements, npm.dependencies, mise.tools, dockerfile.base-image", text: []string{"stage \"build\" image \"team/runtime\"", "registry.example.org:5000/team/runtime:1@sha256:" + strings.Repeat("a", 64) + " → registry.example.org:5000/team/runtime:2@sha256:" + strings.Repeat("b", 64), "1 changed requirement"}},
	{fixture: "complete/minimum.json", complete: true, changes: 1, groupUpdates: 0, checks: "gomod.requirements, npm.dependencies, mise.tools, mise.minimum", text: []string{"mise", "2026.1.0 → 2026.2.0", "1 changed requirement"}},
	{fixture: "complete/mixed.json", complete: true, changes: 7, groupUpdates: 1, checks: "gomod.requirements, npm.dependencies, mise.tools, mise.minimum, mise.task-tools, mise.lockfile, github-actions.step, dockerfile.base-image", text: []string{"example.org/lib", "v1.0.0", "example-lint", "1.0.0", "1.0.0 → 2.0.0", "2026.1.0 → 2026.2.0", "task \"build:web\" tool \"example\"", "job \"lint\" action \"example/actions/check\"", "v1 → v2", "stage \"build\" image \"team/runtime\"", "requested  1 → 2", "locked     1.1.0 → 2.0.0", "7 changed requirements", "1 tool update"}},
	{fixture: "complete/task.json", complete: true, changes: 1, groupUpdates: 0, checks: "gomod.requirements, npm.dependencies, mise.tools, mise.task-tools", text: []string{"task \"build:web\" tool \"example\"", "1.0.0 → 2.0.0", "1 changed requirement"}},
	{fixture: "complete/workflow-empty.json", complete: true, changes: 0, groupUpdates: 0, checks: "gomod.requirements, npm.dependencies, mise.tools, github-actions.step", text: []string{"No dependency changes."}},
	{fixture: "complete/workflow.json", complete: true, changes: 1, groupUpdates: 0, checks: "gomod.requirements, npm.dependencies, mise.tools, github-actions.step", text: []string{"job \"lint\" action \"example/actions/check\"", "v1 → v2", "1 changed requirement"}},
	{fixture: "incomplete/empty-group.json", changes: 0, groupUpdates: 0, checks: "gomod.requirements, npm.dependencies, mise.tools, mise.lockfile", text: []string{"Incomplete mise comparison for .config/mise/mise.lock"}, diagnostics: []string{".config/mise/mise.lock: Missing lockfile in one snapshot."}},
	{fixture: "incomplete/independent-stage.json", changes: 1, groupUpdates: 0, checks: "gomod.requirements, npm.dependencies, mise.tools, dockerfile.base-image", text: []string{"Comparison incomplete", "stage \"runner\" image \"alpine\"", "alpine:3.20 → alpine:3.21"}, diagnostics: []string{"Dockerfile: Cannot compare a variable base image."}},
	{fixture: "incomplete/independent-step.json", changes: 1, groupUpdates: 0, checks: "gomod.requirements, npm.dependencies, mise.tools, github-actions.step", text: []string{"Comparison incomplete", "job \"lint\" action \"example/actions/check\"", "v1 → v2"}, diagnostics: []string{".github/workflows/ci.yml: Cannot compare a step reference containing an expression."}},
	{fixture: "incomplete/independent-task.json", changes: 1, groupUpdates: 0, checks: "gomod.requirements, npm.dependencies, mise.tools, mise.task-tools", text: []string{"Comparison incomplete", "task \"build:web\" tool \"example\"", "1.0.0 → 2.0.0"}, diagnostics: []string{"mise.toml: Unsupported top-level tool request."}},
	{fixture: "incomplete/mixed.json", changes: 3, groupUpdates: 1, checks: "gomod.requirements, npm.dependencies, mise.tools, mise.task-tools, mise.lockfile, github-actions.step, dockerfile.base-image", text: []string{"Comparison incomplete", "task \"build:web\" tool \"example\"", "1.0.0 → 2.0.0", "job \"lint\" action \"example/actions/check\"", "v1 → v2", "stage \"build\" image \"team/runtime\"", "1.1.0 → 2.0.0"}, diagnostics: []string{"apps/web/mise.lock: Some requests could not be matched.", "services/api/mise.toml: Unsupported top-level tool request."}},
	{fixture: "incomplete/task-sibling.json", changes: 1, groupUpdates: 0, checks: "gomod.requirements, npm.dependencies, mise.tools, mise.task-tools", text: []string{"Comparison incomplete", "task \"build:web\" tool \"example\"", "1.0.0 → 2.0.0"}, diagnostics: []string{"mise.toml: Unsupported tool request."}},

	{fixture: "incomplete/unfamiliar-code.json", changes: 1, checks: "gomod.requirements, npm.dependencies, mise.tools, mise.task-tools", text: []string{"Comparison incomplete", "1.0.0 → 2.0.0"}, diagnostics: []string{"mise.toml: Unsupported top-level tool request.", "mise.toml: Unsupported future check."}},

	{fixture: "invalid/changed-flag.json", invalidReason: "changed flag"},
	{fixture: "invalid/complete-with-gap.json", invalidReason: "complete"},
	{fixture: "invalid/disabled-image.json", invalidReason: "disabled check"},
	{fixture: "invalid/duplicate-check.json", invalidReason: "duplicate check"},
	{fixture: "invalid/duplicate-go-requirement.json", invalidReason: "duplicate gomod.requirements"},
	{fixture: "invalid/excluded-stage.json", invalidReason: "excluded"},
	{fixture: "invalid/excluded-task.json", invalidReason: "excluded"},
	{fixture: "invalid/excluded-tool.json", invalidReason: "excluded"},
	{fixture: "invalid/file-wide-exclusion.json", invalidReason: "excluded"},
	{fixture: "invalid/late-unknown-diagnostic.json", invalidReason: "unsupported check"},
	{fixture: "invalid/late-unknown-row.json", invalidReason: "unsupported check"},
	{fixture: "invalid/misplaced-image-tag.json", invalidReason: "tag"},
	{fixture: "invalid/misplaced-job.json", invalidReason: "details"},
	{fixture: "invalid/missing-check.json", invalidReason: "missing check"},
	{fixture: "invalid/missing-lock-diagnostic.json", invalidReason: "missing diagnostic"},
	{fixture: "invalid/ordered-workflow-ref.json", invalidReason: "versionChange"},
	{fixture: "invalid/registry-in-repository.json", invalidReason: "details do not match value"},
	{fixture: "invalid/scratch-image.json", invalidReason: "scratch"},
	{fixture: "invalid/renamed-change-fields.json", invalidReason: "changeType"},
	{fixture: "invalid/injected-total.json", invalidReason: "unexpected field total"},
	{fixture: "invalid/unknown-group-owner.json", invalidReason: "invalid group owner"},
	{fixture: "invalid/unknown-disabled.json", invalidReason: `unsupported check "pnpm.lockfile"`},
	{fixture: "invalid/unknown-enabled-empty.json", invalidReason: "unsupported check"},
	{fixture: "invalid/unknown-scope-key.json", invalidReason: "scope"},
	{fixture: "invalid/unreadable-workflow.json", invalidReason: "excluded"},
	{fixture: "invalid/unselected-directory.json", invalidReason: "pair paths"},
	{fixture: "invalid/wrong-owner.json", invalidReason: "owner"},
}

func TestShowV6ReaderFixtures(t *testing.T) {
	root, err := filepath.Abs("testdata/v6")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())

	for _, tc := range v6ReplayCases {
		t.Run(tc.fixture, func(t *testing.T) {
			path := filepath.Join(root, filepath.FromSlash(tc.fixture))
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			wantExit := 0
			if !tc.complete || tc.invalidReason != "" {
				wantExit = 1
			}
			var results []struct {
				exit int
				out  string
				diag string
			}
			for _, source := range []string{path, "-"} {
				var stdin bytes.Buffer
				if source == "-" {
					stdin.Write(data)
				}
				var out, diag bytes.Buffer
				read := func(data []byte) (report.Report, error) {
					decoded, readErr := report.ReadV6(data)
					if readErr != nil || tc.invalidReason != "" {
						return decoded, readErr
					}
					groups := 0
					if decoded.MiseLock != nil {
						groups += len(decoded.MiseLock.Updates)
					}
					for _, pair := range decoded.MisePairs {
						groups += len(pair.Updates)
					}
					if got := len(decoded.Changes); got != tc.changes {
						t.Errorf("decoded changes = %d, want %d", got, tc.changes)
					}
					if groups != tc.groupUpdates {
						t.Errorf("decoded group updates = %d, want %d", groups, tc.groupUpdates)
					}
					return decoded, nil
				}
				exit := runShowWithReader([]string{source}, &stdin, &out, &diag, read)
				result := struct {
					exit int
					out  string
					diag string
				}{exit: exit, out: out.String(), diag: diag.String()}
				results = append(results, result)
				if exit != wantExit {
					t.Errorf("%s exit = %d, want %d; stderr %q", source, exit, wantExit, result.diag)
				}
				if tc.invalidReason != "" {
					if result.out != "" {
						t.Errorf("%s invalid report wrote stdout %q", source, result.out)
					}
					if !strings.Contains(result.diag, tc.invalidReason) {
						t.Errorf("%s stderr %q does not identify %q", source, result.diag, tc.invalidReason)
					}
					continue
				}
				if !strings.Contains(result.out, "Enabled checks: "+tc.checks+"\n") {
					t.Errorf("%s stdout is missing the enabled checks line %q: %q", source, tc.checks, result.out)
				}
				for _, want := range tc.text {
					if !strings.Contains(result.out, want) {
						t.Errorf("%s stdout is missing %q: %q", source, want, result.out)
					}
				}
				wantDiag := ""
				if len(tc.diagnostics) > 0 {
					wantDiag = strings.Join(tc.diagnostics, "\n") + "\n"
				}
				if result.diag != wantDiag {
					t.Errorf("%s stderr = %q, want %q", source, result.diag, wantDiag)
				}
				if !tc.complete && (strings.Contains(result.out, "changed requirement") || strings.Contains(result.out, "tool update")) {
					t.Errorf("%s incomplete output contains a total: %q", source, result.out)
				}
			}
			if len(results) == 2 && (results[0].exit != results[1].exit || results[0].out != results[1].out || results[0].diag != results[1].diag) {
				t.Errorf("file and stdin replay differ\nfile: exit=%d stdout=%q stderr=%q\nstdin: exit=%d stdout=%q stderr=%q", results[0].exit, results[0].out, results[0].diag, results[1].exit, results[1].out, results[1].diag)
			}
		})
	}
}

func TestShowV6ReaderFixtureFilesMatchTable(t *testing.T) {
	root := "testdata/v6"
	var files []string
	err := fs.WalkDir(os.DirFS(root), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && strings.HasSuffix(name, ".json") {
			files = append(files, name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wants := make([]string, 0, len(v6ReplayCases))
	for _, tc := range v6ReplayCases {
		wants = append(wants, tc.fixture)
	}
	slices.Sort(files)
	slices.Sort(wants)
	if slices.Equal(files, wants) {
		return
	}
	fileSet := make(map[string]bool, len(files))
	for _, name := range files {
		fileSet[name] = true
	}
	wantSet := make(map[string]bool, len(wants))
	for _, name := range wants {
		wantSet[name] = true
	}
	for _, name := range files {
		if !wantSet[name] {
			t.Errorf("fixture %q has no explicit table expectation", name)
		}
	}
	for _, name := range wants {
		if !fileSet[name] {
			t.Errorf("table expectation %q has no fixture", name)
		}
	}
}

func TestShowV6CheckOmission(t *testing.T) {
	data, err := os.ReadFile("testdata/v6/invalid/unknown-disabled.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	type check struct {
		Manager string `json:"manager"`
		Kind    string `json:"kind"`
		Enabled bool   `json:"enabled"`
	}
	var scope struct {
		Checks []check `json:"checks"`
	}
	if err := json.Unmarshal(doc["scope"], &scope); err != nil {
		t.Fatal(err)
	}
	future := check{Manager: "pnpm", Kind: "lockfile", Enabled: false}
	i := slices.Index(scope.Checks, future)
	if i < 0 {
		t.Fatal("fixture must include disabled pnpm.lockfile")
	}
	initial := slices.Delete(scope.Checks, i, i+1)
	if len(initial) != 8 {
		t.Fatalf("expected all eight initial checks, got %v", initial)
	}
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	replay := func(t *testing.T, checks []check, reason string) {
		t.Helper()
		scope.Checks = checks
		encoded, err := json.Marshal(scope)
		if err != nil {
			t.Fatal(err)
		}
		doc["scope"] = encoded
		input, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		checkV6Replay(t, input, reason)
	}

	// A writer without pnpm support and one omitting a disabled pnpm check
	// leave the same evidence. Only the recorded checks should appear.
	t.Run("disabled extension", func(t *testing.T) {
		replay(t, initial, "")
	})
	for i, c := range initial {
		name := c.Manager + "." + c.Kind
		t.Run(name, func(t *testing.T) {
			replay(t, slices.Delete(slices.Clone(initial), i, i+1), "missing check "+name)
		})
	}
}

func TestShowV6RejectsUnsupportedVersions(t *testing.T) {
	for _, version := range []string{"1", "2", "3", "4", "5", "7"} {
		t.Run(version, func(t *testing.T) {
			data := []byte(`{"schemaVersion":` + version + `}`)
			checkV6Replay(t, data, "unsupported schemaVersion")
		})
	}
}

func checkV6Replay(t *testing.T, data []byte, reason string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "report.json")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{file, "-"} {
		var out, diag, stdin bytes.Buffer
		if source == "-" {
			stdin.Write(data)
		}
		exit := runShowWithReader([]string{source}, &stdin, &out, &diag, report.ReadV6)
		if reason == "" {
			const defaults = "Enabled checks: gomod.requirements, npm.dependencies, mise.tools\nNo dependency changes.\n"
			if exit != 0 || out.String() != defaults || diag.Len() != 0 {
				t.Errorf("%s: exit %d, stdout %q, stderr %q", source, exit, out.String(), diag.String())
			}
		} else if exit != 1 || out.Len() != 0 || !strings.Contains(diag.String(), reason) {
			t.Errorf("%s: expected %q, got exit %d, stdout %q, stderr %q", source, reason, exit, out.String(), diag.String())
		}
	}
}

func TestShowV6CustomChanges(t *testing.T) {
	data, err := os.ReadFile("testdata/v6/complete/image.json")
	if err != nil {
		t.Fatal(err)
	}
	if r, err := report.ReadV6(data); err != nil || !r.Complete || len(r.Changes) != 1 {
		t.Fatal("expected a complete v6 report with one built-in finding")
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	var scope struct {
		Checks []json.RawMessage `json:"checks"`
	}
	if err := json.Unmarshal(doc["scope"], &scope); err != nil {
		t.Fatal(err)
	}
	scope.Checks = append(scope.Checks, json.RawMessage(`{"manager":"custom","kind":"regex","enabled":true,"options":{"names":["runtime"]}}`))
	customScope, err := json.Marshal(scope)
	if err != nil {
		t.Fatal(err)
	}
	const changesError = "Cannot read report: customChanges conflicts with scope\n"
	for _, tc := range []struct {
		name              string
		customCheck       bool
		changes, wantDiag string
	}{
		{name: "scope-only", customCheck: true, wantDiag: "Cannot read report: customChanges conflicts with scope\n"},
		{name: "changes-only", changes: `[]`, wantDiag: changesError},
		{name: "empty", customCheck: true, changes: `[]`},
		{
			name: "mixed", customCheck: true,
			changes: `[{"packageFile":"tools","name":"runtime","before":{"1":2},"after":{"PRIVATE":2}}]`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidate := maps.Clone(doc)
			if tc.customCheck {
				candidate["scope"] = customScope
			}
			if tc.changes != "" {
				candidate["customChanges"] = json.RawMessage(tc.changes)
			}
			input, err := json.Marshal(candidate)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "report.json")
			writeFile(t, path, input)
			for _, source := range []string{path, "-"} {
				var stdin, out, diag bytes.Buffer
				if source == "-" {
					stdin.Write(input)
				}
				code := runShowWithReader([]string{source}, &stdin, &out, &diag, report.ReadV6)
				if tc.wantDiag == "" {
					saved, err := report.ReadV6(input)
					if err != nil || code != 0 || diag.Len() != 0 || saved.Custom == nil || out.String() != saved.Text() || strings.Contains(out.String(), "PRIVATE") != (tc.name == "mixed") {
						t.Error("custom replay failed")
					}
					continue
				}
				if code != 1 || out.Len() != 0 || diag.String() != tc.wantDiag {
					t.Errorf("%s: expected rejection without partial output or custom values", source)
				}
			}
		})
	}
}
