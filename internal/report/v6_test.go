package report

import (
	"encoding/json"
	"maps"
	"os"
	"strings"
	"testing"
)

func TestImageReferenceGrammar(t *testing.T) {
	for _, tc := range []struct {
		value string
		valid bool
	}{
		{"example.com/team/app:tag?", false},
		{"example.com/team/app", true},
		{"example.com/team/scratch:1", true},
		{"scratch", false},
		{"ghcr.io/example/app:1", true},
		{"team/app:1", true},
		{"team//app:1", false},
		{"team/app..x:1", false},
		{"Team/app:1", true},
		{"team/app:bad?tag", false},
		{"team/app:1@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", true},
		{"team/app:1@sha256:bad?digest", false},
		{"team/app@sha256:abc", false},
		{"team/app@sha256:" + strings.Repeat("a", 63), false},
		{"team/app@sha256:" + strings.Repeat("a", 64), true},
		{"team/app@sha384:" + strings.Repeat("a", 95), false},
		{"team/app@sha384:" + strings.Repeat("a", 96), true},
		{"team/app@sha512:" + strings.Repeat("a", 127), false},
		{"team/app@sha512:" + strings.Repeat("a", 128), true},
		{"team/app@sha256:" + strings.Repeat("g", 64), false},
		{"Registry.Example/app:1", true},
		{"team/App:1", false},
		{"team/app@@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", false},
		{"[::1]:5000/app:1", true},
		{"[not-ip]:5000/app:1", false},
		{"host:abc/app:1", false},
	} {
		t.Run(tc.value, func(t *testing.T) {
			_, err := ParseImageReference(tc.value)
			if (err == nil) != tc.valid {
				t.Errorf("valid=%t, err=%v", tc.valid, err)
			}
		})
	}
}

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

func TestImageReferenceComponents(t *testing.T) {
	for _, tc := range []struct {
		value, details string
		valid          bool
	}{
		{"example.com/team/scratch:1", `{"registry":"example.com","repository":"team/scratch","tag":"1"}`, true},
		{"ghcr.io/example/app:1", `{"registry":"ghcr.io","repository":"example/app","tag":"1"}`, true},
		{"team/app:1", `{"repository":"team/app","tag":"1"}`, true},
		{"team/app:1", `{"registry":"team","repository":"app","tag":"1"}`, false},
		{"localhost/app", `{"repository":"localhost/app"}`, false},
		{"localhost/app", `{"registry":"localhost","repository":"app"}`, true},
		{"host:5000/app", `{"registry":"host","port":"5000","repository":"app"}`, true},
		{"[::1]:5000/app:2", `{"registry":"[::1]","port":"5000","repository":"app","tag":"2"}`, true},
		{"team/app.v2", `{"repository":"team/app.v2"}`, true},
		{"app.v2", `{"repository":"app.v2"}`, true},
	} {
		t.Run(tc.value, func(t *testing.T) {
			_, err := parseImage([]byte(tc.details), tc.value)
			if (err == nil) != tc.valid {
				t.Errorf("details %s: valid=%t, error=%v", tc.details, tc.valid, err)
			}
		})
	}
}

func TestV6DeclarationIdentities(t *testing.T) {
	data, err := os.ReadFile("../cli/testdata/v6/complete/mixed.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		kind, variant string
		valid         bool
	}{
		{"requirements", "other file", true},
		{"requirements", "other type", false},
		{"dependencies", "same", false},
		{"dependencies", "other type", true},
		{"minimum", "same", false},
		{"tools", "same", false},
	} {
		t.Run(tc.kind+"/"+tc.variant, func(t *testing.T) {
			var doc map[string]any
			if err := json.Unmarshal(data, &doc); err != nil {
				t.Fatal(err)
			}
			for _, item := range doc["changes"].([]any) {
				row := item.(map[string]any)
				if row["kind"] != tc.kind {
					continue
				}
				other := maps.Clone(row)
				switch tc.variant {
				case "other file":
					other["packageFile"] = "nested/go.mod"
				case "other type":
					if tc.kind == "requirements" {
						other["after"] = map[string]any{"value": "v1.0.0", "details": map[string]string{"depType": "indirect"}}
					} else {
						other["before"] = map[string]any{"value": "1.0.0", "details": map[string]string{"depType": "dependencies"}}
					}
				}
				doc["changes"] = []any{row, other}
				input, err := json.Marshal(doc)
				if err != nil {
					t.Fatal(err)
				}
				_, err = ReadV6(input)
				if (err == nil) != tc.valid || err != nil && !strings.Contains(err.Error(), "duplicate") {
					t.Fatalf("valid=%t, got %v", tc.valid, err)
				}
				return
			}
			t.Fatal("missing fixture row")
		})
	}
}
