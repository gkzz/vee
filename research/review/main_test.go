package main

import (
	"encoding/json"
	"os"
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
