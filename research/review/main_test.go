package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func example(t *testing.T, name string) evidence {
	t.Helper()
	data, err := os.ReadFile("cases/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var e evidence
	if err := json.Unmarshal(data, &e); err != nil {
		t.Fatal(err)
	}
	return e
}

func check(t *testing.T, e evidence, view string, want ...string) string {
	t.Helper()
	got, err := render(e, view)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range want {
		if !strings.Contains(got, s) {
			t.Errorf("%s: missing %q in %q", view, s, got)
		}
	}
	return got
}

func TestCalibration(t *testing.T) {
	corp := example(t, "corp-15")
	dot := example(t, "dotfiles-104")
	for _, e := range []evidence{corp, dot} {
		a := check(t, e, "A")
		if a != "No dependency changes.\n" {
			t.Fatal(a)
		}
		if !strings.HasPrefix(check(t, e, "B", e.Scope), a) {
			t.Fatal("B lost original evidence")
		}
	}
	if strings.Count(check(t, corp, "C", "Confirmation", corp.Scope), "\n") != 1 {
		t.Fatal("expected one line")
	}
	check(t, dot, "B", "pnpm-lock.yaml")
	check(t, dot, "C", "Attention", "pnpm-lock.yaml", "pnpm-workspace.yaml")
	check(t, example(t, "vee-191"), "C", "Attention", "textlint", "16.1.4", "pnpm-lock.yaml")
	check(t, example(t, "maestro-91"), "C", "Summary", "maestro", "cli-2.14.0")
}

func TestUnknownAndUnresolved(t *testing.T) {
	e := example(t, "corp-15")
	e.ChangedFiles = nil
	check(t, e, "C", "Attention", "changed files unknown")
	e.ChangedFiles = []string{}
	e.Scope = ""
	check(t, e, "C", "Attention", "scope unknown")
	e.Scope = "npm"
	e.Checks = []string{"check\nversion"}
	check(t, e, "C", "Attention", `check\nversion`)
	e.Checks = nil
	e.ChangedFiles = []string{"sub/pnpm-lock.yaml", "mise.lock"}
	check(t, e, "C", "Attention", "sub/pnpm-lock.yaml", "mise.lock")
}

func TestIncompleteKeepsFindings(t *testing.T) {
	e := example(t, "vee-191")
	e.ChangedFiles = []string{"go.mod", "package.json"}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(e.Report, &raw); err != nil {
		t.Fatal(err)
	}
	raw["complete"] = json.RawMessage("false")
	raw["diagnostics"] = json.RawMessage(`[{"packageFile":"go.mod","code":"goRead","message":"cannot read requirements"}]`)
	e.Report, _ = json.Marshal(raw)
	check(t, e, "A", "Comparison incomplete", "textlint", "go.mod: cannot read requirements")
	check(t, e, "C", "Attention", "textlint", "go.mod", "goRead")
}

func TestMiseCoverage(t *testing.T) {
	e := example(t, "maestro-91")
	e.ChangedFiles = []string{"mise.lock"}
	e.Report = json.RawMessage(`{"schemaVersion":3,"complete":true,"changes":[],"diagnostics":[],
		"misePairs":[{"lockPath":"mise.lock","configPaths":["mise.toml"],"status":"available",
		"updates":[{"name":"node","requested":{"before":"22","after":"22","changed":false},
		"locked":{"before":"22.1","after":"22.2","changed":true}}]}]}`)
	check(t, e, "C", "Summary", "node", "22.2")
	e.Report = json.RawMessage(`{"schemaVersion":2,"complete":true,"changes":[],"diagnostics":[],
		"miseLock":{"path":".config/mise/mise.lock","status":"unavailable","updates":[]}}`)
	e.ChangedFiles = []string{}
	check(t, e, "C", "Attention", "unavailable")
}

func TestRejectInvalidInput(t *testing.T) {
	e := example(t, "corp-15")
	if _, err := render(e, "D"); err == nil {
		t.Fatal("accepted invalid view")
	}
	e.Report = json.RawMessage(`{"complete":true}`)
	if _, err := render(e, "C"); err == nil {
		t.Fatal("accepted malformed report")
	}
}

func TestLongReportKeepsEvidenceAvailable(t *testing.T) {
	e := example(t, "vee-191")
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(e.Report, &raw); err != nil {
		t.Fatal(err)
	}
	var changes []json.RawMessage
	if err := json.Unmarshal(raw["changes"], &changes); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a", "b", "c"} {
		changes = append(changes, json.RawMessage(strings.ReplaceAll(string(changes[0]), "textlint", name)))
	}
	raw["changes"], _ = json.Marshal(changes)
	e.Report, _ = json.Marshal(raw)
	check(t, e, "C", "Attention", "Confirmed changes: 4", "view A")
	check(t, e, "A", "textlint", "4 changed requirements")
}

// Run the real entry point, including exit status and both output streams.
func TestReviewProcess(t *testing.T) {
	if os.Getenv("VEE_REVIEW_CHILD") == "1" {
		main()
		os.Exit(0)
	}
	empty := string(example(t, "corp-15").Report)
	changed := string(example(t, "vee-191").Report)
	run := func(view, input string, valid bool, want string) {
		t.Helper()
		cmd := exec.Command(os.Args[0], "-test.run=^TestReviewProcess$")
		cmd.Env = append(os.Environ(), "VEE_REVIEW_CHILD=1", "VIEW="+view)
		cmd.Stdin = strings.NewReader(input)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if valid {
			if err != nil || stderr.Len() != 0 || !strings.Contains(string(out), want) {
				t.Fatalf("%s: %v stdout=%q stderr=%q", input, err, out, stderr.String())
			}
		} else if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 || len(out) != 0 || stderr.Len() == 0 {
			t.Errorf("%s: %v stdout=%q stderr=%q", input, err, out, stderr.String())
		}
	}
	for _, view := range []string{"A", "B", "C"} {
		for _, fields := range []string{
			`"report":` + changed + `,"report":` + empty,
			`"report":` + empty + `,"changedFiles":["pnpm-lock.yaml"],"changedFiles":[]`,
			`"report":` + empty + `,"checks":["inspect"],"checks":[]`,
			`"report":` + empty + `,"Scope":"npm"`,
			`"report":` + empty + `,"changedFiles":[],"ChangedFiles":[]`,
		} {
			run(view, "{"+fields+"}", false, "")
		}
	}
	prefix := `{"report":` + empty + `,"scope":"npm"`
	for _, invalid := range []string{`null`, `""`, `"  "`, `"../a"`, `"/a"`, `"a//b"`, `"."`, `"a/./b"`, `"a\u0000b"`, `"C:/a"`} {
		run("C", prefix+`,"changedFiles":[`+invalid+`]}`, false, "")
	}
	for _, invalid := range []string{`null`, `" "`} {
		run("C", prefix+`,"checks":[`+invalid+`]}`, false, "")
	}
	run("C", prefix+`,"changedFiles":[]}`, true, "Confirmation")
	run("C", prefix+`,"changedFiles":null}`, true, "Attention")
	run("C", prefix+`}`, true, "Attention")
	run("C", prefix+`} {}`, false, "")
}

func TestContradictoryPaths(t *testing.T) {
	for _, tc := range []struct{ name, file, finding string }{
		{"vee-191", "package.json", "textlint"},
		{"maestro-91", ".config/mise/mise.lock", "maestro"},
	} {
		e := example(t, tc.name)
		e.ChangedFiles = []string{"README.md"}
		check(t, e, "B", tc.finding, "missing from changedFiles: "+tc.file)
		check(t, e, "C", "Attention", tc.finding, "missing from changedFiles: "+tc.file)
		e.ChangedFiles = []string{}
		check(t, e, "C", "Attention", tc.file)
	}
	e := example(t, "corp-15")
	e.Scope = " unknown "
	check(t, e, "C", "Attention", "scope unknown")
	e.Scope = "npm"
	e.ChangedFiles = []string{"old/pnpm-lock.yaml", "new/notes.md"}
	check(t, e, "C", "Attention", "old/pnpm-lock.yaml")
}

func TestIncompleteCutoffWithTwoPairs(t *testing.T) {
	e := example(t, "vee-191")
	e.ChangedFiles = []string{"package.json", "mise.toml", ".config/mise/mise.lock"}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(e.Report, &raw); err != nil {
		t.Fatal(err)
	}
	raw["schemaVersion"] = json.RawMessage("3")
	raw["complete"] = json.RawMessage("false")
	raw["diagnostics"] = json.RawMessage(`[
		{"packageFile":"go.mod","code":"newCode","message":"first diagnostic"},
		{"packageFile":"a/go.mod","code":"next","message":"second diagnostic"}]`)
	raw["misePairs"] = json.RawMessage(`[
		{"lockPath":".config/mise/mise.lock","configPaths":[".config/mise/config.toml"],"status":"available",
		 "updates":[{"name":"go","requested":{"before":"1","after":"1","changed":false},
		 "locked":{"before":"1.1","after":"1.2","changed":true}}]},
		{"lockPath":"mise.lock","configPaths":["mise.toml"],"status":"available",
		 "updates":[{"name":"node","requested":{"before":"22","after":"22.1","changed":true},
		 "locked":{"before":"22.1","after":"22.1","changed":false}}]}]`)
	e.Report, _ = json.Marshal(raw)
	three := check(t, e, "C", "Comparison incomplete", "newCode", "next", "textlint", "tools:node", "tools:go")
	if strings.Contains(three, "missing from changedFiles") {
		t.Fatal(three)
	}
	row := strings.Trim(string(raw["changes"]), "[] \n\t")
	raw["changes"] = json.RawMessage("[" + row + "," + strings.ReplaceAll(row, "textlint", "other") + "]")
	e.Report, _ = json.Marshal(raw)
	check(t, e, "C", "Comparison incomplete", "Confirmed changes: 4", "newCode", "next")
	check(t, e, "A", "first diagnostic", "second diagnostic", "textlint", "other")
	e.ChangedFiles = []string{"package.json"}
	check(t, e, "B", "missing from changedFiles: mise.toml", "missing from changedFiles: .config/mise/mise.lock")
}

func TestCalibrationControls(t *testing.T) {
	direct := example(t, "direct")
	incomplete := example(t, "incomplete")
	for _, view := range []string{"A", "B", "C"} {
		check(t, direct, view, "example", "1.0.0", "1.0.1")
		check(t, incomplete, view, "Comparison incomplete", "go.mod")
	}
	check(t, direct, "C", "Summary")
	if got := check(t, incomplete, "C", "Attention", "goRead"); strings.Contains(got, "No changes") {
		t.Fatal(got)
	}
}
