package report

import (
	"strings"
	"testing"
)

func TestReadGroupedReport(t *testing.T) {
	const row = `{"name":"node","requestedBefore":"22","requestedAfter":"22","lockedBefore":"22.13.0","lockedAfter":"22.14.0","versionChange":"unchanged"}`
	const data = `{"miseLock":{"path":".config/mise/mise.lock","status":"available","updates":[` + row + `]},"changes":[],"diagnostics":[],"complete":true,"schemaVersion":2}`
	r, err := ReadJSON([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Text(); !strings.Contains(got, "22.13.0 → 22.14.0") || !strings.Contains(got, "1 tool update") {
		t.Fatal(got)
	}
	for _, tc := range []struct{ from, to string }{
		{`"lockedBefore":`, `"other":`},
		{`"lockedAfter":`, `"lockedAfter":"x","lockedAfter":`},
		{`"22.14.0"`, `"22.13.0"`},
		{`"unchanged"`, `"upgrade"`},
		{`"available"`, `"unavailable"`},
		{`"available"`, `"incomplete"`},
		{row, row + "," + row},
		{".config/mise/mise.lock", "../mise.lock"},
	} {
		if _, err := ReadJSON([]byte(strings.Replace(data, tc.from, tc.to, 1))); err == nil {
			t.Errorf("accepted %s", tc.to)
		}
	}
}

func TestLockSchemaCompatibility(t *testing.T) {
	const common = `"complete":true,"changes":[],"diagnostics":[]`
	if _, err := ReadJSON([]byte(`{"schemaVersion":2,` + common + `}`)); err == nil {
		t.Fatal("accepted v2 without miseLock")
	}
	r, err := ReadJSON([]byte(`{"miseLock":{"unexpected":true},"schemaVersion":1,` + common + `}`))
	if err != nil || r.MiseLock != nil {
		t.Fatal("v1 should ignore extension", r, err)
	}
}

func TestGroupedTextMergesToolRows(t *testing.T) {
	const data = `{
  "schemaVersion":2,"complete":true,"diagnostics":[],
  "changes":[
    {"manager":"mise","packageFile":".config/mise/config.toml","depName":"go","before":null,"after":{"depType":"tools","value":"1.26.0"},"changeType":"added","versionChange":null},
    {"manager":"mise","packageFile":"mise.toml","depName":"ruby","before":{"depType":"tools","value":"3"},"after":null,"changeType":"removed","versionChange":null}
  ],
  "miseLock":{"path":".config/mise/mise.lock","status":"available","updates":[
    {"name":"bun","requestedBefore":"1.0.0","requestedAfter":"1.1.0","lockedBefore":"1.0.0","lockedAfter":"1.1.0","versionChange":"upgrade"},
    {"name":"maestro","requestedBefore":"cli-2.8.0","requestedAfter":"cli-2.11.0","lockedBefore":"cli-2.8.0","lockedAfter":"cli-2.11.0","versionChange":"unknown"},
    {"name":"node","requestedBefore":"22.1.0","requestedAfter":"22.0.0","lockedBefore":"22.1.0","lockedAfter":"22.0.0","versionChange":"downgrade"}
  ]}
 } `
	r, err := ReadJSON([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	const want = `.config/mise/config.toml
  tools:bun
    requested  ↑ 1.0.0 → 1.1.0
    locked     1.0.0 → 1.1.0
  + tools:go  1.26.0
  tools:maestro
    requested  ? cli-2.8.0 → cli-2.11.0 (version ordering unknown)
    locked     cli-2.8.0 → cli-2.11.0
  tools:node
    requested  ↓ 22.1.0 → 22.0.0
    locked     22.1.0 → 22.0.0

mise.toml
  - tools:ruby  3

3 tool updates, 2 changed requirements
`
	if got := r.Text(); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}
