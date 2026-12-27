package report

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

const (
	nodeUpdate = `{"name":"node","requested":{"before":"22","after":"23","changed":true},"locked":{"before":"22.1","after":"23.1","changed":true}}`
	fixedPair  = `{"lockPath":".config/mise/mise.lock","configPaths":[".config/mise/config.toml"],"status":"available","updates":[` + nodeUpdate + `]}`
	rootPair   = `{"lockPath":"mise.lock","configPaths":["mise.toml"],"status":"available","updates":[` + nodeUpdate + `]}`
	rootIssue  = `{"packageFile":"mise.lock","code":"miseLockIncomplete","message":"failed match"}`
	minIssue   = `{"packageFile":"mise.toml","code":"unsupportedMiseMinVersion","message":"invalid min_version"}`
	otherIssue = `{"packageFile":"go.mod","code":"goRead","message":"cannot read requirements"}`
)

func v3Report(pairs, diagnostics string) string {
	complete := "true"
	if diagnostics != "" {
		complete = "false"
	}
	return `{"misePairs":[` + pairs + `],"changes":[],"diagnostics":[` + diagnostics + `],"complete":` + complete + `,"schemaVersion":3}`
}

func TestReadJSONV3PreservesMisePairs(t *testing.T) {
	empty := strings.Replace(rootPair, nodeUpdate, "", 1)
	ambiguous := strings.Replace(empty, "available", "incomplete", 1)
	for name, input := range map[string]string{
		"empty":                  v3Report("", ""),
		"unchanged":              v3Report(empty, ""),
		"unavailable":            v3Report(strings.Replace(empty, "available", "unavailable", 1), ""),
		"request only":           v3Report(strings.Replace(rootPair, `"after":"23.1","changed":true`, `"after":"22.1","changed":false`, 1), ""),
		"same tool in two pairs": v3Report(fixedPair+","+rootPair, ""),
		"unrelated issue":        v3Report(fixedPair, otherIssue),
		"minimum and pair":       v3Report(ambiguous, minIssue+","+rootIssue),
		"new diagnostic code":    v3Report(ambiguous, strings.Replace(rootIssue, "miseLockIncomplete", "futureCode", 1)),
		"partial":                v3Report(strings.Replace(rootPair, "available", "incomplete", 1), rootIssue+","+otherIssue),
		"ambiguous":              v3Report(strings.Replace(ambiguous, `"mise.toml"`, `".mise.toml","mise.toml"`, 1), rootIssue),
		"orphan":                 v3Report(strings.Replace(ambiguous, `"mise.toml"`, "", 1), rootIssue),
	} {
		t.Run(name, func(t *testing.T) {
			got, err := ReadJSON([]byte(input))
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := got.JSON()
			if err != nil {
				t.Fatal(err)
			}
			var before, after map[string]any
			if err := json.Unmarshal([]byte(input), &before); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(encoded), &after); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(before, after) {
				t.Errorf("round trip changed report: %s", encoded)
			}
		})
	}
}

func TestReadJSONV3RejectsInvalidMisePairs(t *testing.T) {
	valid := v3Report(rootPair, "")
	partial := strings.Replace(rootPair, "available", "incomplete", 1)
	duplicate := `{"manager":"mise","packageFile":"mise.toml","depName":"node","before":{"depType":"tools","value":"22"},"after":{"depType":"tools","value":"23"},"changeType":"modified","versionChange":"upgrade"}`
	replace := func(a, b string) string {
		t.Helper()
		if !strings.Contains(valid, a) {
			t.Fatalf("missing test pattern %q", a)
		}
		return strings.Replace(valid, a, b, 1)
	}
	for name, input := range map[string]string{
		"missing pairs":           replace("misePairs", "ignored"),
		"legacy lock":             replace(`"misePairs":`, `"miseLock":null,"misePairs":`),
		"null pairs":              replace("["+rootPair+"]", "null"),
		"null config paths":       replace(`["mise.toml"]`, "null"),
		"wrong lock":              replace("mise.lock", "../mise.lock"),
		"wrong config":            replace("mise.toml", groupedConfig),
		"orphan marked available": replace(`"mise.toml"`, ""),
		"ambiguous with updates":  v3Report(strings.Replace(partial, `"mise.toml"`, `".mise.toml","mise.toml"`, 1), rootIssue),
		"unknown status":          replace("available", "unknown"),
		"unavailable with update": replace("available", "unavailable"),
		"minimum only":            v3Report(partial, minIssue),
		"missing diagnostic":      v3Report(partial, otherIssue),
		"inconsistent diagnostic": v3Report(rootPair, rootIssue),
		"duplicate lock":          v3Report(rootPair+","+rootPair, ""),
		"unordered locks":         v3Report(rootPair+","+fixedPair, ""),
		"duplicate config":        v3Report(strings.Replace(partial, `"mise.toml"`, `"mise.toml","mise.toml"`, 1), rootIssue),
		"duplicate tool":          replace(nodeUpdate, nodeUpdate+","+nodeUpdate),
		"unordered tools":         replace(nodeUpdate, nodeUpdate+","+strings.Replace(nodeUpdate, "node", "bun", 1)),
		"double counting":         replace(`"changes":[]`, `"changes":[`+duplicate+`]`),
		"missing flag":            replace(`,"changed":true`, ""),
		"wrong flag type":         replace(`"changed":true`, `"changed":"true"`),
		"requested mismatch":      replace(`"changed":true`, `"changed":false`),
		"locked mismatch":         replace(`"after":"23.1"`, `"after":"22.1"`),
		"unchanged":               replace(nodeUpdate, `{"name":"node","requested":{"before":"22","after":"22","changed":false},"locked":{"before":"22","after":"22","changed":false}}`),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ReadJSON([]byte(input)); err == nil {
				t.Fatalf("accepted %s", input)
			}
		})
	}
}

func TestV3EncodingAndDisplay(t *testing.T) {
	input := strings.Replace(v3Report(rootPair, ""), "node", `n\u001bode`, 1)
	r, err := ReadJSON([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	const want = `mise.toml
  lockfile: mise.lock
  tools:"n\x1bode"
    requested  22 → 23
    locked     22.1 → 23.1

1 tool update
`
	if got := r.Text(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	r.MisePairs[0].Updates[0].Locked.After = "\xff"
	if err := r.ValidateEncoding(); err == nil {
		t.Fatal("accepted invalid UTF-8 in locked version")
	}
}

func TestMinimumBeforeGroupedMiseTool(t *testing.T) {
	const minimum = `{"manager":"mise","packageFile":".config/mise/config.toml","depName":"mise","before":null,"after":{"depType":"minimum","value":"2"},"changeType":"added","versionChange":null}`
	const v2 = `{"schemaVersion":2,"complete":true,"changes":[],"diagnostics":[],"miseLock":{"path":".config/mise/mise.lock","status":"available","updates":[{"name":"mise","requestedBefore":"1","requestedAfter":"1","lockedBefore":"1.0","lockedAfter":"1.1","versionChange":"unchanged"}]}}`
	for name, input := range map[string]string{
		"v2": v2,
		"v3": v3Report(strings.Replace(fixedPair, "node", "mise", 1), ""),
	} {
		t.Run(name, func(t *testing.T) {
			r, err := ReadJSON([]byte(strings.Replace(input, `"changes":[]`, `"changes":[`+minimum+`]`, 1)))
			if err != nil {
				t.Fatal(err)
			}
			out := r.Text()
			_, rest, ok := strings.Cut(out, "minimum:mise")
			if !ok || !strings.Contains(rest, "tools:mise") {
				t.Fatalf("expected minimum before grouped tool: %s", out)
			}
		})
	}
}

func TestEmptyReportMisePairsByVersion(t *testing.T) {
	for _, version := range []int{1, 2, 3, 4} {
		r := Report{SchemaVersion: version, Complete: true, Changes: []Change{}, Diagnostics: []Diagnostic{}}
		if version == 2 {
			r.MiseLock = &MiseLock{Path: ".config/mise/mise.lock", Status: "unavailable", Updates: []ToolUpdate{}}
		}
		if version == 4 {
			r.MiseLockDirs = []string{".config/flutter"}
		}
		data, err := r.JSON()
		if err != nil {
			t.Fatal(err)
		}
		if version < 3 && strings.Contains(data, `"misePairs"`) {
			t.Errorf("unexpected misePairs in v%d: %s", version, data)
		}
		if _, err := ReadJSON([]byte(data)); err != nil {
			t.Errorf("v%d: %v: %s", version, err, data)
		}
	}
}
