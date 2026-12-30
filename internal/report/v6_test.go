package report

import (
	"encoding/json"
	"maps"
	"os"
	"strings"
	"testing"
)

func TestV6Envelope(t *testing.T) {
	data, err := os.ReadFile("../cli/testdata/v6/complete/defaults.json")
	if err != nil {
		t.Fatal(err)
	}
	report, err := ReadV6(data)
	if err != nil {
		t.Fatal(err)
	}
	if encoded, err := report.JSON(); err == nil || encoded != "" {
		t.Fatal("legacy writer encoded a replay-only report")
	}
	for _, version := range []string{"1", "2", "3", "4", "5", "7", "6.0"} {
		if _, err := ReadV6([]byte(`{"schemaVersion":` + version + `}`)); err == nil || !strings.Contains(err.Error(), "unsupported schemaVersion") {
			t.Errorf("version %s: %v", version, err)
		}
	}
}

func TestV6Validation(t *testing.T) {
	for _, tc := range []struct{ fixture, old, new, reason string }{
		{"complete/defaults", `"complete": true`, `"complete": true,"complete": false`, "duplicate"},
		{"complete/defaults", `"changes": []`, `"changes": null`, "changes"},
		{"complete/defaults", `"groups": []`, `"Groups": []`, "groups"},
		{"complete/defaults", `"enabled":true`, `"enabled":false`, "mandatory"},
		{"complete/defaults", `"enabled":false`, `"enabled":false,"options":null`, "options"},
		{"complete/defaults", `"gomod"`, `"\ud800"`, "surrogate"},
		{"complete/defaults", `"gomod"`, "\xff", "UTF-8"},
		{"complete/directories-empty", "apps/web", "../web", "directories"},
		{"complete/image", `"Dockerfile"`, `"Dockerfile.dev.dockerignore"`, "packageFile"},
		{"complete/image", `"port": "5000"`, `"port": "1234"`, "match value"},
		{"complete/workflow", `"v2"`, `"${{ inputs.version }}"`, "literal ref"},
		{"invalid/late-unknown-diagnostic", `"kind": "future"`, `"kind": "tools"`, ""},
	} {
		t.Run(tc.fixture+"/"+tc.reason, func(t *testing.T) {
			data, err := os.ReadFile("../cli/testdata/v6/" + tc.fixture + ".json")
			if err != nil {
				t.Fatal(err)
			}
			input := strings.Replace(string(data), tc.old, tc.new, 1)
			if input == string(data) {
				t.Fatal("fixture pattern missing")
			}
			r, err := ReadV6([]byte(input))
			if tc.reason == "" {
				if err != nil || r.Complete || len(r.Diagnostics) != 2 || r.Diagnostics[1].Code != "futureDiagnostic" {
					t.Fatalf("unknown diagnostic on known check: %v, %+v", err, r.Diagnostics)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.reason) || r.SchemaVersion != 0 {
				t.Fatalf("expected rejection for %q, got %v", tc.reason, err)
			}
		})
	}
}

func TestV6MissingDirectoryEvidence(t *testing.T) {
	for _, tc := range []struct {
		manager, kind, file, code string
		conflict                  bool
	}{
		{"dockerfile", "base-image", "apps/web/Dockerfile", "dockerfileImageUnsupported", true},
		{"github-actions", "step", ".github/workflows/ci.yml", "workflowUnreadable", true},
		{"github-actions", "step", ".github/workflows/ci.yml", "workflowReferenceUnsupported", true},
		{"dockerfile", "base-image", "apps/web/Dockerfile", "futureReason", false},
		{"dockerfile", "base-image", "apps/web/Dockerfile", "manifestAbsenceUnverified", false},
	} {
		t.Run(tc.code, func(t *testing.T) {
			data, err := os.ReadFile("../cli/testdata/v6/complete/directories-empty.json")
			if err != nil {
				t.Fatal(err)
			}
			dir := "apps/web"
			if tc.manager == "github-actions" {
				dir = ".github"
			}
			input := strings.NewReplacer(
				`"complete": true`, `"complete": false`,
				`"apps/web"`, `"`+dir+`"`,
				`"kind":"`+tc.kind+`","enabled":false`, `"kind":"`+tc.kind+`","enabled":true`,
				`"diagnostics": []`, `"diagnostics": [
 {"manager":"mise","kind":"lockfile","packageFile":"`+dir+`","code":"miseLockDirectoryMissing","message":"Missing directory."},
 {"manager":"`+tc.manager+`","kind":"`+tc.kind+`","packageFile":"`+tc.file+`","code":"`+tc.code+`","message":"Comparison incomplete."}]`,
			).Replace(string(data))
			_, err = ReadV6([]byte(input))
			if tc.conflict {
				if err == nil || !strings.Contains(err.Error(), "missing mise directory") {
					t.Fatalf("expected directory conflict, got %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestV6RepeatedReferences(t *testing.T) {
	for _, tc := range []struct {
		name, fixture, firstStage, secondStage, secondFile string
		reject                                             bool
	}{
		{"same named stage", "image", "build", "build", "Dockerfile", true},
		{"different stage", "image", "build", "runner", "Dockerfile", false},
		{"same alias in another file", "image", "build", "build", "api/Dockerfile", false},
		{"anonymous stages", "image", "", "", "Dockerfile", false},
		{"repeated workflow step", "workflow", "", "", ".github/workflows/ci.yml", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := os.ReadFile("../cli/testdata/v6/complete/" + tc.fixture + ".json")
			if err != nil {
				t.Fatal(err)
			}
			var doc map[string]any
			if err := json.Unmarshal(data, &doc); err != nil {
				t.Fatal(err)
			}
			row := doc["changes"].([]any)[0].(map[string]any)
			second := maps.Clone(row)
			second["packageFile"] = tc.secondFile
			if tc.fixture == "image" {
				row["details"] = map[string]any{"stage": stageAlias(tc.firstStage)}
				second["details"] = map[string]any{"stage": stageAlias(tc.secondStage)}
			}
			doc["changes"] = []any{row, second}
			input, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			r, err := ReadV6(input)
			if tc.reject {
				if err == nil || !strings.Contains(err.Error(), "duplicate stage") || len(r.Changes) != 0 {
					t.Fatalf("expected duplicate stage rejection, got %v and %d changes", err, len(r.Changes))
				}
			} else if err != nil || len(r.Changes) != 2 {
				t.Fatalf("expected two independent changes, got %v and %d changes", err, len(r.Changes))
			}
		})
	}
}

func stageAlias(alias string) *string {
	if alias == "" {
		return nil
	}
	return &alias
}
