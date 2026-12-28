package report

import (
	"strings"
	"testing"
)

func TestTaskScope(t *testing.T) {
	const task = `{"manager":"mise","packageFile":"mise.toml","task":"build:web","depName":"node","before":null,"after":{"depType":"taskTools","value":"22"},"changeType":"added","versionChange":null}`
	const full = `{"changes":[` + task + `],"complete":true,"diagnostics":[],"scope":{"miseTaskTools":true,"miseMinVersion":false,"miseLock":"off"},"schemaVersion":5}`
	r, err := ReadJSON([]byte(full))
	if err != nil || !strings.Contains(r.Text(), `"build:web"`) {
		t.Fatal(err, r)
	}
	for _, pair := range [][2]string{
		{task, task + "," + task},
		{`"task":"build:web",`, ""},
		{`"build:web"`, "null"},
		{"taskTools", "tools"},
		{"miseTaskTools", "other"},
		{"miseMinVersion", "other"},
		{"true,\"miseMinVersion", "false,\"miseMinVersion"},
		{`"off"`, `"fixed"`},
		{`"off"`, `"expanded"`},
		{`"off"`, `"auto"`},
		{`"changes"`, `"misePairs":[],"changes"`},
		{`"schemaVersion":5`, `"schemaVersion":4`},
		{task, `{"manager":"mise","packageFile":"mise.toml","depName":"mise","before":null,"after":{"depType":"minimum","value":"1"},"changeType":"added","versionChange":null}`},
		{task, `{"manager":"mise","packageFile":"mise.toml","task":"build","depName":"node","before":{"depType":"tools","value":"1"},"after":{"depType":"taskTools","value":"2"},"changeType":"modified","versionChange":"unknown"}`},
	} {
		input := strings.Replace(full, pair[0], pair[1], 1)
		if _, err := ReadJSON([]byte(input)); err == nil {
			t.Error(input)
		}
	}
}

func TestInvalidTaskLockPayloads(t *testing.T) {
	for _, data := range []string{
		taskV5(taskScopeExpanded, `,"misePairs":[],"miseLockDirs":[]`, ""),
		taskV5(taskScopeExpanded, `,"misePairs":null`, ""),
		taskV5(taskScopeExpanded, `,"misePairs":[],"miseLockDirs":null`, ""),
		taskV5(taskScopeExpanded, `,"misePairs":[],"miseLock":`+fixedAvailable, ""),
		taskV5(taskScopeFixed, `,"miseLock":`+fixedAvailable+`,"misePairs":[]`, ""),
		taskV5(taskScopeOff, `,"miseLock":null`, ""),
	} {
		if _, err := ReadJSON([]byte(data)); err == nil {
			t.Error(data)
		}
	}
}

func TestTaskDeclarationTypes(t *testing.T) {
	for version := 1; version <= 5; version++ {
		found := false
		for pair := range DeclarationTypes(version) {
			if pair == (DeclarationType{"mise", "taskTools"}) {
				found = true
			}
		}
		if found != (version == 5) {
			t.Errorf("v%d: taskTools listed = %t", version, found)
		}
	}
}
