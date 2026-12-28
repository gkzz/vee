package diff

import (
	"slices"
	"strings"
	"testing"
)

const taskToolsPath = ".config/mise/config.toml"

func compareTaskTools(t *testing.T, before, after string, beforeRegular, afterRegular bool) Result {
	t.Helper()
	old := Inventory{taskToolsPath: {ID: before, Regular: beforeRegular}}
	next := Inventory{taskToolsPath: {ID: after, Regular: afterRegular}}
	result, err := (Options{MiseTaskTools: true, MiseMinVersion: true}).Compare(old, next, []string{taskToolsPath}, func(id string) (string, error) {
		return id, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestMiseTaskToolsComparedIndependently(t *testing.T) {
	result := compareTaskTools(t, `min_version = "1.0.0"
tools.node = "22.1.0"
[tasks."test:install".tools]
node = "24.22.3"
`, `min_version = "2.0.0"
tools.node = "22.2.0"
[tasks."test:install".tools]
node = "24.24.0"
`, true, true)
	want := []RequirementChange{
		{Path: taskToolsPath, Module: "mise", BeforeType: "minimum", AfterType: "minimum", Before: "1.0.0", After: "2.0.0"},
		{Path: taskToolsPath, Module: "node", BeforeType: "tools", AfterType: "tools", Before: "22.1.0", After: "22.2.0"},
		{Path: taskToolsPath, Module: "node", Task: "test:install", BeforeType: "taskTools", AfterType: "taskTools", Before: "24.22.3", After: "24.24.0"},
	}
	if !slices.Equal(result.Requirements, want) || len(result.ComparisonIssues) != 0 {
		t.Fatalf("got %+v, want %+v", result, want)
	}
}

func TestMiseTaskToolsIdentityAndRename(t *testing.T) {
	result := compareTaskTools(t, `[tasks.build.tools]
node = "22"
[tasks."test:install".tools]
node = "24"
`, `[tasks."build".tools]
node = "23"
[tasks."test:install".tools]
node = "25"
[tasks.test.tools]
"install:node" = "1"
`, true, true)
	want := []RequirementChange{
		{Path: taskToolsPath, Module: "node", Task: "build", BeforeType: "taskTools", AfterType: "taskTools", Before: "22", After: "23"},
		{Path: taskToolsPath, Module: "install:node", Task: "test", AfterType: "taskTools", After: "1"},
		{Path: taskToolsPath, Module: "node", Task: "test:install", BeforeType: "taskTools", AfterType: "taskTools", Before: "24", After: "25"},
	}
	if !slices.Equal(result.Requirements, want) || len(result.ComparisonIssues) != 0 {
		t.Fatalf("got %+v, want %+v", result, want)
	}
}

func TestMiseTaskToolsInlineTablesAndPolicyOnlyChanges(t *testing.T) {
	result := compareTaskTools(t, `[tasks.build.tools]
node = { version = "22.1.0", minimum_release_age = "14d" }
[tasks.test.tools]
node = "23"
`, `[tasks.build.tools]
node = { version = "22.1.0", minimum_release_age = "7d" }
[tasks.test.tools]
node = { version = "24", minimum_release_age = "14d" }
`, true, true)
	want := []RequirementChange{{Path: taskToolsPath, Module: "node", Task: "test", BeforeType: "taskTools", AfterType: "taskTools", Before: "23", After: "24"}}
	if !slices.Equal(result.Requirements, want) || len(result.ComparisonIssues) != 0 {
		t.Fatalf("got %+v, want %+v", result, want)
	}
}

func TestMiseTaskToolsUnsupportedRequestKeepsIndependentRows(t *testing.T) {
	before := `tools.go = "1.20.0"
min_version = "1.0.0"
[tasks.build.tools]
node = { version = "22", minimum_release_age = "14d" }
go = "1.20.0"
[tasks.test.tools]
node = "23"
`
	after := `tools.go = "1.21.0"
min_version = "2.0.0"
[tasks.build.tools]
node = { version = 22 }
go = "1.21.0"
[tasks.test.tools]
node = "24"
`
	result := compareTaskTools(t, before, after, true, true)
	want := []RequirementChange{
		{Path: taskToolsPath, Module: "mise", BeforeType: "minimum", AfterType: "minimum", Before: "1.0.0", After: "2.0.0"},
		{Path: taskToolsPath, Module: "go", BeforeType: "tools", AfterType: "tools", Before: "1.20.0", After: "1.21.0"},
		{Path: taskToolsPath, Module: "go", Task: "build", BeforeType: "taskTools", AfterType: "taskTools", Before: "1.20.0", After: "1.21.0"},
		{Path: taskToolsPath, Module: "node", Task: "test", BeforeType: "taskTools", AfterType: "taskTools", Before: "23", After: "24"},
	}
	issues := result.ComparisonIssues[taskToolsPath]
	if !slices.Equal(result.Requirements, want) || len(issues) != 1 || issues[0].Code != "miseTaskToolsUnsupported" {
		t.Fatalf("got %+v with issues %+v, want %+v and one task diagnostic", result.Requirements, issues, want)
	}
}

func TestMiseTaskToolsUnsupportedContainerExcludesOneTask(t *testing.T) {
	result := compareTaskTools(t, `tools.go = "1"
[tasks.build.tools]
node = "22"
[tasks.test.tools]
node = "23"
`, `tools.go = "2"
[tasks.build]
tools = ["node"]
[tasks.test.tools]
node = "24"
`, true, true)
	want := []RequirementChange{
		{Path: taskToolsPath, Module: "go", BeforeType: "tools", AfterType: "tools", Before: "1", After: "2"},
		{Path: taskToolsPath, Module: "node", Task: "test", BeforeType: "taskTools", AfterType: "taskTools", Before: "23", After: "24"},
	}
	issues := result.ComparisonIssues[taskToolsPath]
	if !slices.Equal(result.Requirements, want) || len(issues) != 1 || issues[0].Code != "miseTaskToolsUnsupported" {
		t.Fatalf("got %+v with issues %+v, want %+v and one task diagnostic", result.Requirements, issues, want)
	}
}

func TestMiseTaskToolsTopLevelFailureDoesNotHideTaskChanges(t *testing.T) {
	result := compareTaskTools(t, `tools.node = ["22"]
min_version = "1.0.0"
[tasks.build.tools]
node = "22"
`, `tools.node = ["24"]
min_version = "2.0.0"
[tasks.build.tools]
node = "24"
`, true, true)
	want := []RequirementChange{{Path: taskToolsPath, Module: "node", Task: "build", BeforeType: "taskTools", AfterType: "taskTools", Before: "22", After: "24"}}
	issues := result.ComparisonIssues[taskToolsPath]
	if !slices.Equal(result.Requirements, want) || len(issues) != 1 || issues[0].Code != "unsupportedMiseDeclaration" {
		t.Fatalf("got %+v with issues %+v, want %+v and one top-level diagnostic", result.Requirements, issues, want)
	}
}

func TestMiseTaskToolsUnchangedUnsupportedValueStillReports(t *testing.T) {
	result := compareTaskTools(t, `[tasks.build.tools]
node = { version = 22, secret = "do not print" }
[tasks.test.tools]
node = "23"
`, `[tasks.build.tools]
node = { version = 22, secret = "do not print" }
[tasks.test.tools]
node = "24"
`, true, true)
	if len(result.Requirements) != 1 || result.Requirements[0].Task != "test" || len(result.ComparisonIssues[taskToolsPath]) != 1 || result.ComparisonIssues[taskToolsPath][0].Code != "miseTaskToolsUnsupported" {
		t.Fatalf("unexpected result %+v", result)
	}
	if got := result.ComparisonIssues[taskToolsPath][0].Message; got == "" || strings.Contains(got, "do not print") {
		t.Fatalf("unsupported value leaked in diagnostic %q", got)
	}
}

func TestMiseTaskToolsNonRegularFileSuppressesAllDeclarations(t *testing.T) {
	result := compareTaskTools(t, `tools.go = "1"
[tasks.build.tools]
node = "22"
`, `tools.go = "2"
[tasks.build.tools]
node = "24"
`, true, false)
	if len(result.Requirements) != 0 || len(result.ComparisonIssues[taskToolsPath]) != 1 || result.ComparisonIssues[taskToolsPath][0].Code != "nonRegularManifest" {
		t.Fatalf("unexpected result %+v", result)
	}
}

func TestTaskExclusionsInBothDirections(t *testing.T) {
	const invalid = `tasks.build.tools.node = ["private"]
tasks.build.tools.go = false`
	for _, peer := range []string{`tasks.build.tools = ["private"]`, `tasks.build.tools = {node="22", go="1"}`} {
		for _, sides := range [][2]string{{invalid, peer}, {peer, invalid}} {
			got := compareTaskTools(t, sides[0], sides[1], true, true)
			issues := got.ComparisonIssues[taskToolsPath]
			if len(got.Requirements) != 0 || len(issues) == 0 {
				t.Fatal(got)
			}
			if strings.Contains(peer, "private") {
				if len(issues) != 1 || !strings.Contains(issues[0].Message, "table") {
					t.Fatal(issues)
				}
			} else if len(issues) != 2 || !strings.Contains(issues[0].Message, `"go"`) || !strings.Contains(issues[1].Message, `"node"`) {
				t.Fatal(issues)
			}
			for _, issue := range issues {
				if issue.Code != "miseTaskToolsUnsupported" || strings.Contains(issue.Message, "private") {
					t.Fatal(issue)
				}
			}
		}
	}
}

func TestTaskDiagnosticByteBoundary(t *testing.T) {
	tasks := map[string]any{"テスト": map[string]any{"tools": false}}
	budget := taskDiagnosticLimit
	_, issues, err := compareTasks("mise.toml", nil, tasks, &budget)
	if err != nil || len(issues) != 1 {
		t.Fatal(issues, err)
	}
	size := len(issues[0].Message)
	for _, remaining := range []int{size, size - 1} {
		left := remaining
		_, issues, err := compareTasks("mise.toml", nil, tasks, &left)
		if remaining == size {
			if err != nil || left != 0 || len(issues) != 1 {
				t.Fatal(left, issues, err)
			}
		} else if err == nil || len(issues) != 0 {
			t.Fatal(left, issues, err)
		}
	}
}
