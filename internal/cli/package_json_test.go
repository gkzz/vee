package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/diff"
)

func TestPackageJSONStagedMixedOrderingAndValues(t *testing.T) {
	initTestRepository(t)
	writeFile(t, "go.mod", []byte("module example.org/project\n\nrequire example.org/lib v1.0.0\n"))
	writeFile(t, "package.json", []byte(`{"dependencies":{"zeta":"1.0.0","empty":""},"devDependencies":{"foo":"1.0.0"}}`))
	if err := os.Mkdir("nested", 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, "nested/package.json", []byte(`{"devDependencies":{"foo":"1.0.0"}}`))
	testGit(t, "add", ".")
	commitRevision(t, "baseline")
	writeFile(t, "go.mod", []byte("module example.org/project\n\nrequire example.org/lib v1.1.0\n"))
	writeFile(t, "package.json", []byte(`{"dependencies":{"zeta":"2.0.0","empty":""},"devDependencies":{"foo":"2.0.0"}}`))
	writeFile(t, "nested/package.json", []byte(`{"devDependencies":{"foo":"2.0.0"}}`))
	testGit(t, "add", ".")
	want := "go.mod\n  ↑ example.org/lib  v1.0.0 → v1.1.0\n\nnested/package.json\n  ↑ devDependencies:foo  1.0.0 → 2.0.0\n\npackage.json\n  ↑ dependencies:zeta  1.0.0 → 2.0.0\n  ↑ devDependencies:foo  1.0.0 → 2.0.0\n\n4 changed requirements\n"
	writeFile(t, "package.json", []byte(`{"dependencies":{"zeta":"9.0.0"}}`)) // Unstaged edits do not affect the selected index.
	checkDiff(t, 0, want)
	var out, diag bytes.Buffer
	code := Run(t.Context(), []string{"diff", "--staged", "--json"}, &out, &diag)
	if code != 0 || diag.Len() != 0 {
		t.Fatalf("exit %d stderr %q", code, diag.String())
	}
	var report diffReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if !report.Complete || len(report.Changes) != 4 {
		t.Fatalf("unexpected report: %s", out.String())
	}
	if report.Changes[0].Manager != "gomod" || report.Changes[1].PackageFile != "nested/package.json" || report.Changes[2].After.DepType != "dependencies" || report.Changes[3].After.DepType != "devDependencies" {
		t.Fatalf("wrong ordering or ecosystem fields: %s", out.String())
	}
	if report.Changes[2].DepName != "zeta" || report.Changes[2].Before == nil || report.Changes[2].Before.Value != "1.0.0" || report.Changes[2].After == nil || report.Changes[2].After.Value != "2.0.0" || report.Changes[2].VersionChange == nil || *report.Changes[2].VersionChange != versionUpgrade {
		t.Fatalf("wrong npm values: %s", out.String())
	}
}

func TestPackageJSONRevisionAndInvalidInput(t *testing.T) {
	initTestRepository(t)
	writeFile(t, "go.mod", []byte("module example.org/project\n"))
	writeFile(t, "package.json", []byte(`{"devDependencies":{"foo":"1.0.0"}}`))
	testGit(t, "add", ".")
	commitRevision(t, "baseline")
	base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
	writeFile(t, "package.json", []byte(`{"devDependencies":{"foo":"2.0.0"}}`))
	testGit(t, "add", "package.json")
	commitRevision(t, "update")
	head := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
	checkRevisionDiff(t, []string{"diff", base + "..." + head}, 0, "package.json\n  ↑ devDependencies:foo  1.0.0 → 2.0.0\n\n1 changed requirement\n", "")
	writeFile(t, "package.json", []byte(`{"devDependencies":{"foo":`))
	testGit(t, "add", "package.json")
	for _, format := range []string{"json", "default"} {
		var out, diag bytes.Buffer
		args := []string{"diff", "--staged"}
		if format == "json" {
			args = append(args, "--json")
		}
		if code := Run(t.Context(), args, &out, &diag); code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), `Cannot compare staged dependency declarations: invalid package.json at "package.json": invalid JSON syntax`) {
			t.Fatalf("invalid JSON: exit %d stdout %q stderr %q", code, out.String(), diag.String())
		}
	}
}

func TestPackageJSONStagedSymlinkIsIncompleteButKeepsGoChanges(t *testing.T) {
	initTestRepository(t)
	writeFile(t, "go.mod", []byte("module example.org/project\n\nrequire example.org/lib v1.0.0\n"))
	writeFile(t, "package.json", []byte(`{"dependencies":{"foo":"1.0.0"}}`))
	testGit(t, "add", ".")
	commitRevision(t, "baseline")
	writeFile(t, "go.mod", []byte("module example.org/project\n\nrequire example.org/lib v1.1.0\n"))
	testGit(t, "add", "go.mod")
	if err := os.Remove("package.json"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", "package.json"); err != nil {
		t.Fatal(err)
	}
	testGit(t, "add", "package.json")
	var out, diag bytes.Buffer
	code := Run(t.Context(), []string{"diff", "--staged"}, &out, &diag)
	if code != 1 || !strings.Contains(out.String(), "example.org/lib") || !strings.Contains(out.String(), "Comparison incomplete") || !strings.Contains(diag.String(), "package.json") {
		t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), diag.String())
	}
}

func TestPackageJSONSectionMovesAndUnknownVersions(t *testing.T) {
	initTestRepository(t)
	writeFile(t, "package.json", []byte(`{"dependencies":{"empty":"","foo":"2.10.0","range":"^1","alias":"npm:a@1","unchanged":"latest"}}`))
	testGit(t, "add", "package.json")
	commitRevision(t, "before")
	writeFile(t, "package.json", []byte(`{"dependencies":{"foo":"2.9.0","range":"^2","alias":"npm:a@2","unchanged":"latest"},"devDependencies":{"empty":"","tool":"workspace:*"}}`))
	testGit(t, "add", "package.json")
	checkDiff(t, 0, `package.json
  ? dependencies:alias  npm:a@1 → npm:a@2 (version ordering unknown)
  ↓ dependencies:foo  2.10.0 → 2.9.0
  ? dependencies:range  ^1 → ^2 (version ordering unknown)
  = devDependencies:empty  "" (version unchanged) (type: dependencies to devDependencies)
  + devDependencies:tool  workspace:*

5 changed requirements
`)
	commitRevision(t, "after")
	var out, diag bytes.Buffer
	base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD^")))
	if code := Run(t.Context(), []string{"diff", base + "...HEAD", "--json"}, &out, &diag); code != 0 || diag.Len() != 0 {
		t.Fatalf("exit %d: %s", code, diag.String())
	}
	var report diffReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil || !report.Complete || len(report.Changes) != 5 || len(report.Diagnostics) != 0 {
		t.Fatalf("%s %v", out.String(), err)
	}
	wants := []versionChange{versionUnknown, versionDowngrade, versionUnknown, versionUnchanged}
	for i, want := range wants {
		row := report.Changes[i]
		if row.Manager != "npm" || row.VersionChange == nil || *row.VersionChange != want {
			t.Fatalf("change %d: %+v", i, row)
		}
	}
	if row := report.Changes[4]; row.ChangeType != changeAdded || row.VersionChange != nil {
		t.Fatalf("addition should have no version direction: %+v", row)
	}
	moved := report.Changes[3]
	if moved.Before == nil || moved.Before.DepType != "dependencies" || moved.Before.Value != "" || moved.After == nil || moved.After.DepType != "devDependencies" || moved.After.Value != "" {
		t.Fatal(out.String())
	}
}

func TestPackageJSONOnlyExactTriplesHaveDirection(t *testing.T) {
	for _, version := range []string{"", "1", "1.2", "01.2.3", "v1.2.3", "1.2.3-beta", "1.2.3+build", "~1.2.3", "workspace:*", "latest", "file:../lib"} {
		if got := classifyVersionChange(diff.RequirementChange{Path: "package.json", Before: version, After: "2.0.0"}); got != versionUnknown {
			t.Errorf("%q: %s", version, got)
		}
	}
}

func TestPackageJSONDistinctTextValues(t *testing.T) {
	initTestRepository(t)
	writeFile(t, "package.json", []byte(`{"dependencies":{"foo":"","bar":"1.0.0","left":"a → b","right":"a"}}`))
	testGit(t, "add", "package.json")
	commitRevision(t, "baseline")
	writeFile(t, "package.json", []byte(`{"dependencies":{"foo":"\"\"","bar":"1.0.0 ","left":"c","right":"b → c"}}`))
	testGit(t, "add", "package.json")
	checkDiff(t, 0, `package.json
  ? dependencies:bar  1.0.0 → "1.0.0 " (version ordering unknown)
  ? dependencies:foo  "" → "\"\"" (version ordering unknown)
  ? dependencies:left  "a → b" → c (version ordering unknown)
  ? dependencies:right  a → "b → c" (version ordering unknown)

4 changed requirements
`)
}
