package report

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestReadJSONPreservesReport(t *testing.T) {
	input := `{
  "schemaVersion": 1,
  "complete": false,
  "changes": [
    {"manager":"npm","packageFile":"b/package.json","depName":"empty","before":null,"after":{"depType":"dependencies","value":""},"changeType":"added","versionChange":null},
    {"manager":"gomod","packageFile":"a/go.mod","depName":"removed","before":{"depType":"require","value":"v1.0.0"},"after":null,"changeType":"removed","versionChange":null},
    {"manager":"npm","packageFile":"a/package.json","depName":"type-only","before":{"depType":"dependencies","value":"1.0.0"},"after":{"depType":"devDependencies","value":"1.0.0"},"changeType":"modified","versionChange":"unchanged"},
    {"manager":"npm","packageFile":"a/package.json","depName":"upgrade","before":{"depType":"dependencies","value":"1.0.0"},"after":{"depType":"dependencies","value":"2.0.0"},"changeType":"modified","versionChange":"upgrade"},
    {"manager":"npm","packageFile":"c/package.json","depName":"downgrade","before":{"depType":"dependencies","value":"2.0.0"},"after":{"depType":"dependencies","value":"1.0.0"},"changeType":"modified","versionChange":"downgrade"},
    {"manager":"npm","packageFile":"d/package.json","depName":"same-order","before":{"depType":"dependencies","value":"1.0.0"},"after":{"depType":"dependencies","value":"1.0.0+build"},"changeType":"modified","versionChange":"equalPrecedence"},
    {"manager":"npm","packageFile":"e/package.json","depName":"range","before":{"depType":"dependencies","value":"^1"},"after":{"depType":"dependencies","value":"latest"},"changeType":"modified","versionChange":"unknown"}
  ],
  "diagnostics": [{"packageFile":"z/mise.toml","code":"futureDiagnosticCode","message":"Shown as data; do not parse this."}],
  "futureField": {"anything": true}
}`
	got, err := ReadJSON([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	if got.SchemaVersion != 1 || got.Complete || len(got.Changes) != 7 || len(got.Diagnostics) != 1 {
		t.Fatalf("unexpected report header or lengths: %+v", got)
	}
	if got.Changes[0].PackageFile != "b/package.json" || got.Changes[1].PackageFile != "a/go.mod" {
		t.Fatalf("reader reordered changes: %#v", got.Changes[:2])
	}
	if got.Changes[0].After == nil || got.Changes[0].After.Value != "" || got.Changes[0].Before != nil || got.Changes[0].VersionChange != nil {
		t.Fatalf("empty value and null sides were not preserved: %#v", got.Changes[0])
	}
	if got.Changes[2].Before.DepType == got.Changes[2].After.DepType || got.Changes[2].Before.Value != got.Changes[2].After.Value {
		t.Fatalf("type-only change was not preserved: %#v", got.Changes[2])
	}
	want := []VersionChange{VersionUnchanged, VersionUpgrade, VersionDowngrade, VersionEqualPrecedence, VersionUnknown}
	for i, version := range want {
		change := got.Changes[i+2]
		if change.ChangeType != ChangeModified || change.VersionChange == nil || *change.VersionChange != version {
			t.Errorf("change %d = %#v, want modified/%q", i+2, change, version)
		}
	}
	if got.Diagnostics[0].Code != "futureDiagnosticCode" || got.Diagnostics[0].Message != "Shown as data; do not parse this." {
		t.Fatalf("new diagnostic was not preserved: %#v", got.Diagnostics[0])
	}
}

func TestReadJSONRejectsInvalidReports(t *testing.T) {
	const added = `{"manager":"npm","packageFile":"package.json","depName":"x","before":null,"after":{"depType":"dependencies","value":"1.0.0"},"changeType":"added","versionChange":null}`
	const modified = `{"manager":"npm","packageFile":"package.json","depName":"x","before":{"depType":"dependencies","value":"1.0.0"},"after":{"depType":"dependencies","value":"2.0.0"},"changeType":"modified","versionChange":"upgrade"}`
	const empty = `{"schemaVersion":1,"complete":true,"changes":[],"diagnostics":[]}`
	valid := func(change string) []byte {
		return []byte(`{"schemaVersion":1,"complete":true,"changes":[` + change + `],"diagnostics":[]}`)
	}
	replace := func(input, old, new string) []byte { return []byte(strings.Replace(input, old, new, 1)) }
	for name, input := range map[string][]byte{
		"mise missing both sides":       valid(`{"manager":"mise","packageFile":"mise.toml","depName":"mise","before":null,"after":null,"changeType":"added","versionChange":null}`),
		"wrong minimum name":            valid(`{"manager":"mise","packageFile":"mise.toml","depName":"go","before":null,"after":{"depType":"minimum","value":"1"},"changeType":"added","versionChange":null}`),
		"minimum to tool":               valid(`{"manager":"mise","packageFile":"mise.toml","depName":"mise","before":{"depType":"minimum","value":"1"},"after":{"depType":"tools","value":"2"},"changeType":"modified","versionChange":"unknown"}`),
		"not object":                    []byte(`[]`),
		"unknown schema":                replace(empty, `"schemaVersion":1`, `"schemaVersion":3`),
		"missing field":                 replace(empty, `,"diagnostics":[]`, ``),
		"wrong case key":                replace(empty, `"schemaVersion"`, `"SchemaVersion"`),
		"null changes":                  replace(empty, `"changes":[]`, `"changes":null`),
		"wrong field type":              replace(empty, `"schemaVersion":1`, `"schemaVersion":"1"`),
		"duplicate root key":            replace(empty, `"complete":true`, `"complete":true,"complete":true`),
		"escaped duplicate key":         replace(empty, `"complete":true`, `"complete":true,"com\u0070lete":true`),
		"duplicate in row":              valid(strings.Replace(added, `"manager":"npm"`, `"manager":"npm","manager":"npm"`, 1)),
		"nested duplicate in array":     []byte(`{"schemaVersion":1,"complete":true,"changes":[],"diagnostics":[],"extra":[{"x":1,"x":2}]}`),
		"duplicate under ignored field": []byte(`{"schemaVersion":1,"complete":true,"changes":[],"diagnostics":[],"extra":{"x":1,"x":2}}`),
		"trailing object":               []byte(empty + " {}"),
		"trailing data":                 []byte(empty + " nope"),
		"malformed at eof":              []byte(`{"schemaVersion":1,"complete":true,"changes":[`),
		"invalid utf8":                  replace(empty, `"complete":true`, "\"x\":\"\xff\",\"complete\":true"),
		"wrong declaration type":        valid(strings.Replace(added, `"dependencies"`, `"tools"`, 1)),
		"null after":                    valid(strings.Replace(added, `"after":{"depType":"dependencies","value":"1.0.0"}`, `"after":null`, 1)),
		"null value":                    valid(strings.Replace(added, `"value":"1.0.0"`, `"value":null`, 1)),
		"missing after":                 valid(strings.Replace(added, `,"after":{"depType":"dependencies","value":"1.0.0"}`, ``, 1)),
		"added with version":            valid(strings.Replace(added, `"versionChange":null`, `"versionChange":"unknown"`, 1)),
		"removed with after":            valid(strings.Replace(added, `"changeType":"added"`, `"changeType":"removed"`, 1)),
		"modified missing before":       valid(strings.Replace(modified, `"before":{"depType":"dependencies","value":"1.0.0"}`, `"before":null`, 1)),
		"modified null version change":  valid(strings.Replace(modified, `"versionChange":"upgrade"`, `"versionChange":null`, 1)),
		"unchanged different values":    valid(strings.Replace(modified, `"versionChange":"upgrade"`, `"versionChange":"unchanged"`, 1)),
		"unknown manager":               valid(strings.Replace(added, `"manager":"npm"`, `"manager":"other"`, 1)),
		"unknown change":                valid(strings.Replace(added, `"changeType":"added"`, `"changeType":"future"`, 1)),
		"unknown version label":         valid(strings.Replace(modified, `"versionChange":"upgrade"`, `"versionChange":"future"`, 1)),
		"incomplete without diagnostic": replace(empty, `"complete":true`, `"complete":false`),
		"complete with diagnostic":      []byte(`{"schemaVersion":1,"complete":true,"changes":[],"diagnostics":[{"packageFile":"mise.toml","code":"new","message":"x"}]}`),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ReadJSON(input); err == nil {
				t.Fatalf("ReadJSON accepted invalid report %s", input)
			}
		})
	}
}

func TestReadJSONIgnoresExtensions(t *testing.T) {
	const row = `{"manager":"mise","packageFile":"mise.toml","depName":"node","before":{"depType":"tools","value":"1.0.0"},"after":{"depType":"tools","value":"2.0.0"},"changeType":"modified","versionChange":"unknown"}`
	data := `{"schemaVersion":1,"complete":true,"changes":[` + row + `],"diagnostics":[]}`
	extended := strings.Replace(data, `"manager"`, `"extra":[{"n":1e999}],"Manager":false,"manager"`, 1)
	for _, raw := range []string{data, extended} {
		r, err := ReadJSON([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		// Trust the recorded label even though the current producer would infer an upgrade.
		const want = "mise.toml\n  ? tools:node  1.0.0 → 2.0.0 (version ordering unknown)\n\n1 changed requirement\n"
		if got := r.Text(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func BenchmarkReadJSON(b *testing.B) {
	var data bytes.Buffer
	data.WriteString(`{"schemaVersion":1,"complete":true,"changes":[`)
	const rows = 98000
	for i := 0; i < rows; i++ {
		if i != 0 {
			data.WriteByte(',')
		}
		fmt.Fprintf(&data, `{"manager":"npm","packageFile":"sample/package.json","depName":"pkg-%05d","before":null,"after":{"depType":"dependencies","value":"1.0.0"},"changeType":"added","versionChange":null}`, i)
	}
	data.WriteString(`],"diagnostics":[]}`)
	b.SetBytes(int64(data.Len()))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ReadJSON(data.Bytes()); err != nil {
			b.Fatal(err)
		}
	}
}
