package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/report"
)

const emptyReport = `{"schemaVersion":1,"complete":true,"changes":[],"diagnostics":[]}`
const partialReport = `{"schemaVersion":1,"complete":false,"changes":[
{"manager":"npm","packageFile":"p\n","depName":"lib\t","changeType":"added","before":null,"after":{"depType":"dependencies","value":"1\u001b"},"versionChange":null}
],"diagnostics":[{"packageFile":"z\r","code":"future","message":"line\nbreak"},{"packageFile":"a","code":"another","message":"second"}]}`

func TestShowWithoutGit(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	t.Setenv("GITHUB_STEP_SUMMARY", "summary")
	writeFile(t, "summary", []byte("original"))
	const usage = "Usage: vee show <path|->\nUse - to read a JSON v1, v2, v3, v4 or v5 report from standard input.\n"
	for _, tc := range []struct {
		args                  []string
		input, stdout, stderr string
		exit                  int
	}{
		{[]string{"-h"}, "", usage, "", 0},
		{[]string{"--help"}, "", usage, "", 0},
		{[]string{"-"}, emptyReport, "No dependency changes.\n", "", 0},
		{[]string{"report.json"}, emptyReport, "No dependency changes.\n", "", 0},
		{[]string{"-"}, partialReport, "Comparison incomplete\n\n\"p\\n\"\n  + dependencies:\"lib\\t\"  \"1\\x1b\"\n", "\"z\\r\": \"line\\nbreak\"\na: second\n", 1},
	} {
		if tc.args[0] == "report.json" {
			writeFile(t, "report.json", []byte(tc.input))
		}
		var out, diag bytes.Buffer
		code := runShow(tc.args, strings.NewReader(tc.input), &out, &diag)
		if code != tc.exit || out.String() != tc.stdout || diag.String() != tc.stderr {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", tc.args, code, out.String(), diag.String())
		}
	}
	if data, err := os.ReadFile("summary"); err != nil || string(data) != "original" {
		t.Fatalf("summary changed: %q %v", data, err)
	}
}

func TestShowErrors(t *testing.T) {
	t.Chdir(t.TempDir())
	writeFile(t, "bad", []byte(partialReport+"!"))
	for _, args := range [][]string{{"show"}, {"show", "--json"}, {"show", "--help", "bad"}, {"show", "a", "b"}, {"show", "-", "bad"}} {
		var out, diag bytes.Buffer
		if c := Run(t.Context(), args, &out, &diag); c != 2 || out.Len() != 0 || !strings.HasPrefix(diag.String(), "Error: ") || strings.Count(diag.String(), "Usage: vee show") != 1 {
			t.Errorf("%v: %d %q %q", args, c, out.String(), diag.String())
		}
	}
	for _, path := range []string{"bad", "missing\nfile"} {
		var out, diag bytes.Buffer
		if c := Run(t.Context(), []string{"show", path}, &out, &diag); c != 1 || out.Len() != 0 || strings.Count(diag.String(), "\n") != 1 {
			t.Errorf("%q: %d %q %q", path, c, out.String(), diag.String())
		}
	}
	writeFile(t, "ok", []byte(emptyReport))
	for _, args := range [][]string{{"show"}, {"show", "--help"}, {"show", "ok"}} {
		if c := Run(t.Context(), args, &shortFailWriter{}, &shortFailWriter{}); c != 1 {
			t.Errorf("write failure %v: %d", args, c)
		}
	}
}

func checkShowDeclarations(t *testing.T, data []byte) {
	t.Helper()
	var saved report.Report
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	seen := make(map[report.DeclarationType]bool)
	for _, change := range saved.Changes {
		if change.After != nil {
			seen[report.DeclarationType{Manager: change.Manager, DepType: change.After.DepType}] = true
		}
	}
	for pair := range report.DeclarationTypes(saved.SchemaVersion) {
		if !seen[pair] {
			t.Errorf("missing staged fixture for %s/%s", pair.Manager, pair.DepType)
		}
	}
}

func TestShowMatchesDiff(t *testing.T) {
	initTestRepository(t)
	testGit(t, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "baseline")
	writeFile(t, "go.mod", []byte(`module example.org/app
require example.org/lib v1.0.0
require example.org/transitive v1.0.0 // indirect
`))
	writeFile(t, "package.json", []byte(`{"dependencies":{"lib":"1.0.0"},"devDependencies":{"test":"2.0.0"}}`))
	writeFile(t, "mise.toml", []byte("min_version = '1.0.0'\n[tools]\nnode = \"22\"\n[tasks.test.tools]\nnode = \"24\"\n"))
	testGit(t, "add", "go.mod", "package.json", "mise.toml")
	for status, name := range []string{"complete", "incomplete"} {
		if status == 1 {
			writeFile(t, "mise.toml", []byte("[tools]\nnode = [\"20\",\"22\"]\n"))
			testGit(t, "add", "mise.toml")
		}
		var saved, want, wantErr bytes.Buffer
		if code := Run(t.Context(), []string{"diff", "--staged", "--mise-min-version"}, &want, &wantErr); code != status {
			t.Fatal(wantErr.String())
		}
		if code := Run(t.Context(), []string{"diff", "--staged", "--mise-min-version", "--json"}, &saved, io.Discard); code != status {
			t.Fatal(code)
		}
		if status == 0 {
			checkShowDeclarations(t, saved.Bytes())
			var tasks bytes.Buffer
			if code := Run(t.Context(), []string{"diff", "--staged", "--mise-min-version", "--mise-task-tools", "--json"}, &tasks, io.Discard); code != 0 {
				t.Fatal(code)
			}
			checkShowDeclarations(t, tasks.Bytes())
			if _, err := report.ReadJSON(tasks.Bytes()); err != nil {
				t.Fatal(err)
			}
		}
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			installGitWrapper(t, "touch called; exit 99")
			writeFile(t, "saved", saved.Bytes())
			var out, diag bytes.Buffer
			if c := Run(t.Context(), []string{"show", "saved"}, &out, &diag); c != status || out.String() != want.String() || diag.String() != wantErr.String() {
				t.Fatalf("exit %d stdout %q stderr %q", c, out.String(), diag.String())
			}
			out.Reset()
			diag.Reset()
			if c := runShow([]string{"-"}, &saved, &out, &diag); c != status || out.String() != want.String() || diag.String() != wantErr.String() {
				t.Fatalf("stdin: exit %d stdout %q stderr %q", c, out.String(), diag.String())
			}
			if _, err := os.Stat("called"); !os.IsNotExist(err) {
				t.Fatal("show invoked Git")
			}
		})
	}
}

func TestShowLimit(t *testing.T) {
	t.Chdir(t.TempDir())
	const limit = 32 << 20
	data := bytes.Repeat([]byte{' '}, limit+1)
	copy(data, emptyReport)
	for _, size := range []int{limit, limit + 1} {
		writeFile(t, "input", data[:size])
		for _, name := range []string{"input", "-"} {
			var out, diag bytes.Buffer
			in := bytes.NewReader(data[:size])
			code := runShow([]string{name}, in, &out, &diag)
			if name != "-" && in.Len() != size {
				t.Fatal("file input also consumed stdin")
			}
			if size == limit {
				if code != 0 || out.String() != "No dependency changes.\n" || diag.Len() != 0 {
					t.Fatalf("%s at limit: exit %d, %q, %q", name, code, out.String(), diag.String())
				}
			} else if code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), "32 MiB") {
				t.Fatalf("%s over limit: exit %d, %q, %q", name, code, out.String(), diag.String())
			}
		}
	}
}

func TestShowReadsOnlyExplicitStdin(t *testing.T) {
	for _, args := range [][]string{nil, {"--help"}, {"-", "unexpected"}} {
		in := strings.NewReader(emptyReport)
		runShow(args, in, io.Discard, io.Discard)
		if in.Len() != len(emptyReport) {
			t.Errorf("%v consumed stdin", args)
		}
	}
}

func TestShowRejectsUnpairedSurrogates(t *testing.T) {
	const row = `{"manager":"npm","packageFile":"PATH/package.json","depName":"lib","before":null,"after":{"depType":"dependencies","value":"1"},"changeType":"added","versionChange":null}`
	report := func(path string) string {
		return strings.Replace(emptyReport, `"changes":[]`, `"changes":[`+strings.Replace(row, "PATH", path, 1)+`]`, 1)
	}
	for _, input := range []string{
		report(`\ud800`), report(`\uDC00`), report(`\ud800\uD800`), report(`\ud800\u0000`),
		strings.Replace(emptyReport, "{", `{"extra":{"\udfff":0},`, 1),
	} {
		var out, diag bytes.Buffer
		code := runShow([]string{"-"}, strings.NewReader(input), &out, &diag)
		if code != 1 || out.Len() != 0 || diag.Len() == 0 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", input, code, out.String(), diag.String())
		}
	}
	for path, want := range map[string]string{`\uD83D\ude00`: "😀", `\\ud800`: `\ud800`, `\ufffd`: `"�/package.json"`} {
		var out, diag bytes.Buffer
		code := runShow([]string{"-"}, strings.NewReader(report(path)), &out, &diag)
		if code != 0 || !strings.HasPrefix(out.String(), want) || diag.Len() != 0 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", path, code, out.String(), diag.String())
		}
	}
}

func TestShowRejectsConflictingDirectoryDiagnostics(t *testing.T) {
	const data = `{"schemaVersion":4,"complete":false,"miseLockDirs":["apps"],"misePairs":[],"changes":[],"diagnostics":[
	{"packageFile":"apps","code":"miseLockDirectoryMissing","message":"Selected directory is missing."},
	{"packageFile":"apps/web/go.mod","code":"nonRegularManifest","message":"Not a regular file."}]}`
	t.Chdir(t.TempDir())
	writeFile(t, "report.json", []byte(data))
	for _, path := range []string{"report.json", "-"} {
		var out, diag bytes.Buffer
		code := runShow([]string{path}, strings.NewReader(data), &out, &diag)
		if code != 1 || out.Len() != 0 || !strings.HasPrefix(diag.String(), "Cannot read report: ") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", path, code, out.String(), diag.String())
		}
	}
}
