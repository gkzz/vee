package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestReportTypeTransitions(t *testing.T) {
	initTestRepository(t)
	writeFile(t, "go.mod", []byte("module example.org/app\nrequire example.org/lib v1.0.0 // indirect\n"))
	writeFile(t, "package.json", []byte(`{"devDependencies":{"typescript":"5.9.0"}}`))
	testGit(t, "add", ".")
	commitRevision(t, "before")
	base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
	writeFile(t, "go.mod", []byte("module example.org/app\nrequire example.org/lib v1.0.0\n"))
	writeFile(t, "package.json", []byte(`{"dependencies":{"typescript":"5.8.0"}}`))
	testGit(t, "add", ".")
	const wantText = `go.mod
  = example.org/lib  v1.0.0 (version unchanged) (type: indirect to require)

package.json
  ↓ dependencies:typescript  5.9.0 → 5.8.0 (type: devDependencies to dependencies)

2 changed requirements
`
	const wantJSON = `{"schemaVersion":1,"complete":true,"changes":[{"manager":"gomod","packageFile":"go.mod","depName":"example.org/lib","before":{"depType":"indirect","value":"v1.0.0"},"after":{"depType":"require","value":"v1.0.0"},"changeType":"modified","versionChange":"unchanged"},{"manager":"npm","packageFile":"package.json","depName":"typescript","before":{"depType":"devDependencies","value":"5.9.0"},"after":{"depType":"dependencies","value":"5.8.0"},"changeType":"modified","versionChange":"downgrade"}],"diagnostics":[]}` + "\n"
	for _, mode := range []string{"--staged", base + "...HEAD"} {
		if mode != "--staged" {
			commitRevision(t, "after")
		}
		for _, tc := range []struct {
			flags  []string
			status int
			output string
		}{
			{nil, 0, wantText}, {[]string{"--json"}, 0, wantJSON}, {[]string{"--format", "text"}, 2, ""}, {[]string{"--format", "json"}, 2, ""},
		} {
			var out, err bytes.Buffer
			args := append([]string{"diff", mode}, tc.flags...)
			if code := Run(t.Context(), args, &out, &err); code != tc.status || out.String() != tc.output || (err.Len() == 0) != (code == 0) {
				t.Errorf("%v: status %d, stdout %q stderr %q", args, code, out.String(), err.String())
			}
		}
	}
}

func TestReportEncodingFailureInBothFormats(t *testing.T) {
	testRepository(t)
	stageInvalidUTF8Manifest(t, "120000", "missing")
	for _, args := range [][]string{{"diff", "--staged"}, {"diff", "--staged", "--json"}} {
		var out, diag bytes.Buffer
		if code := Run(t.Context(), args, &out, &diag); code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), "invalid UTF-8") {
			t.Errorf("%v: status %d stdout %q stderr %q", args, code, out.String(), diag.String())
		}
	}
}

func TestReportEmptyValuesAndRangeMove(t *testing.T) {
	initTestRepository(t)
	writeFile(t, "package.json", []byte(`{"dependencies":{"old":"","range":"^2"}}`))
	testGit(t, "add", "package.json")
	commitRevision(t, "before")
	base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
	writeFile(t, "package.json", []byte(`{"devDependencies":{"new":"","range":"^2"}}`))
	testGit(t, "add", "package.json")

	const want = `{"schemaVersion":1,"complete":true,"changes":[
		{"manager":"npm","packageFile":"package.json","depName":"old",
		 "before":{"depType":"dependencies","value":""},"after":null,
		 "changeType":"removed","versionChange":null},
		{"manager":"npm","packageFile":"package.json","depName":"new",
		 "before":null,"after":{"depType":"devDependencies","value":""},
		 "changeType":"added","versionChange":null},
		{"manager":"npm","packageFile":"package.json","depName":"range",
		 "before":{"depType":"dependencies","value":"^2"},"after":{"depType":"devDependencies","value":"^2"},
		 "changeType":"modified","versionChange":"unchanged"}
	],"diagnostics":[]}`
	checkDiffJSON(t, 0, want)
	commitRevision(t, "after")
	var compact bytes.Buffer
	if err := json.Compact(&compact, []byte(want)); err != nil {
		t.Fatal(err)
	}
	checkRevisionDiff(t, []string{"diff", base + "...HEAD", "--json"}, 0, compact.String()+"\n", "")
}
