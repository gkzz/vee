package cli

import (
	"bytes"
	"fmt"
	"slices"
	"testing"

	"github.com/gkzz/vee/internal/report"
)

type settingsExampleRow struct {
	manager, file, name, depType, task, before, after string
}

type settingsExampleLockUpdate struct {
	path, before, after string
}

type settingsExampleCase struct {
	name, example string
	files         map[string]string
	flags         []string
	schema        int
	lockDirs      []string
	rows          []settingsExampleRow
	locks         []settingsExampleLockUpdate
}

func TestProjectSettingsExamplesAndScopeChanges(t *testing.T) {
	const both = "minimum-version-and-lockfiles"
	const fixed = ".config/mise/mise.lock"
	const web = "apps/web/mise.lock"
	config := func(minimum, task string) string {
		return fmt.Sprintf("min_version='%s'\n[tools]\nnode='22'\n[tasks.test.tools]\nnode='%s'\n", minimum, task)
	}
	lock := func(version string) string {
		return fmt.Sprintf("lockfile_version=4\n[[tools.node]]\nbackend='core:node'\nspecifiers=['22']\nversion='%s'\n", version)
	}
	const tools = "[tools]\nnode='22'\n"
	base := map[string]string{
		"package.json": `{"devDependencies":{"example-linter":"1.0.0"}}`,
		"mise.toml":    config("1.0.0", "20"), "mise.lock": lock("22.2.0"),
		".config/mise/config.toml": tools, fixed: lock("22.1.0"),
		"apps/web/mise.toml": tools, web: lock("22.3.0"),
		"apps/api/mise.toml": tools, "apps/api/mise.lock": lock("22.4.0"),
	}
	all := map[string]string{
		"package.json": `{"devDependencies":{"example-linter":"1.1.0"}}`,
		"mise.toml":    config("1.1.0", "21"),
		fixed:          lock("22.1.1"), "mise.lock": lock("22.2.1"),
		web: lock("22.3.1"), "apps/api/mise.lock": lock("22.4.1"),
	}
	rootOnly := map[string]string{"mise.lock": all["mise.lock"]}
	webOnly := map[string]string{web: all[web]}
	minOnly := map[string]string{"mise.toml": config("1.1.0", "20")}
	taskOnly := map[string]string{"mise.toml": config("1.0.0", "21")}

	npm := settingsExampleRow{"npm", "package.json", "example-linter", "devDependencies", "", "1.0.0", "1.1.0"}
	minimum := settingsExampleRow{"mise", "mise.toml", "mise", "minimum", "", "1.0.0", "1.1.0"}
	task := settingsExampleRow{"mise", "mise.toml", "node", "taskTools", "test", "20", "21"}
	fixedUpdate := settingsExampleLockUpdate{fixed, "22.1.0", "22.1.1"}
	rootUpdate := settingsExampleLockUpdate{"mise.lock", "22.2.0", "22.2.1"}
	webUpdate := settingsExampleLockUpdate{web, "22.3.0", "22.3.1"}
	expanded := []settingsExampleLockUpdate{fixedUpdate, rootUpdate}
	selectWeb := []string{"--mise-lock-expanded", "--mise-lock-dir", "apps/web"}

	cases := []settingsExampleCase{
		{name: "declarations", files: all, schema: 1, rows: []settingsExampleRow{npm}},
		{name: "minimum", example: "minimum-version", files: all, schema: 1, rows: []settingsExampleRow{minimum, npm}},
		{name: "lockfiles", example: "lockfiles", files: all, schema: 3, rows: []settingsExampleRow{npm}, locks: expanded},
		{name: "both", example: both, files: all, schema: 3, rows: []settingsExampleRow{minimum, npm}, locks: expanded},
		{
			name: "fixed override", example: both, files: all, flags: []string{"--mise-lock"}, schema: 2,
			rows: []settingsExampleRow{minimum, npm}, locks: []settingsExampleLockUpdate{fixedUpdate},
		},
		{
			name: "selected directory", example: both, files: all, flags: selectWeb, schema: 4, lockDirs: []string{"apps/web"},
			rows: []settingsExampleRow{minimum, npm}, locks: []settingsExampleLockUpdate{fixedUpdate, webUpdate, rootUpdate},
		},
		{
			name: "task tools", example: both, files: all, flags: []string{"--mise-task-tools"}, schema: 5,
			rows: []settingsExampleRow{minimum, npm, task}, locks: expanded,
		},

		// A complete empty result can mean no edit or an edit outside the selected checks.
		{name: "unchanged", schema: 1},
		{name: "root lock default", files: rootOnly, schema: 1},
		{name: "root lock fixed", files: rootOnly, flags: []string{"--mise-lock"}, schema: 2},
		{name: "root lock expanded", files: rootOnly, example: "lockfiles", schema: 3, locks: []settingsExampleLockUpdate{rootUpdate}},
		{name: "nested lock expanded", files: webOnly, example: both, schema: 3},
		{name: "nested lock selected", files: webOnly, example: both, flags: selectWeb, schema: 4, lockDirs: []string{"apps/web"}, locks: []settingsExampleLockUpdate{webUpdate}},
		{name: "minimum default", files: minOnly, schema: 1},
		{name: "minimum enabled", files: minOnly, example: "minimum-version", schema: 1, rows: []settingsExampleRow{minimum}},
		{name: "task default", files: taskOnly, schema: 1},
		{name: "task with settings", files: taskOnly, example: both, schema: 3},
		{name: "task enabled", files: taskOnly, example: both, flags: []string{"--mise-task-tools"}, schema: 5, rows: []settingsExampleRow{task}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var settings string
			if tc.example != "" {
				settings = settingsExample(t, tc.example)
			}
			initTestRepository(t)
			stageFiles(t, base)
			if tc.example != "" {
				stageFiles(t, map[string]string{".veerc.json": settings})
			}
			commitRevision(t, "baseline")
			testGit(t, "update-ref", "refs/remotes/origin/main", "HEAD")
			stageFiles(t, tc.files)
			check := func(target string) {
				t.Helper()
				args := []string{"diff", target, "--json"}
				if tc.example != "" {
					args = append(args, "--config")
				}
				assertSettingsExampleReport(t, append(args, tc.flags...), tc)
			}
			check("--staged")
			testGit(t, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "candidate")
			check("origin/main...HEAD")
		})
	}
}

func assertSettingsExampleReport(t *testing.T, args []string, tc settingsExampleCase) {
	t.Helper()
	var out, diag bytes.Buffer
	if code := Run(t.Context(), args, &out, &diag); code != 0 || diag.Len() != 0 {
		t.Fatalf("%v: exit %d stdout %s stderr %s", args, code, out.String(), diag.String())
	}
	got, err := report.ReadJSON(out.Bytes())
	if err != nil {
		t.Fatalf("%v: invalid report: %v: %s", args, err, out.String())
	}
	if got.SchemaVersion != tc.schema || !got.Complete || len(got.Diagnostics) != 0 {
		t.Fatalf("%v: schema=%d complete=%v diagnostics=%v", args, got.SchemaVersion, got.Complete, got.Diagnostics)
	}
	if tc.schema == 5 {
		if got.Scope == nil || !got.Scope.MiseTaskTools || !got.Scope.MiseMinVersion || got.Scope.MiseLock != "expanded" {
			t.Fatalf("%v: scope=%+v, want tasks, min_version and expanded locks", args, got.Scope)
		}
	} else if got.Scope != nil {
		t.Fatalf("%v: non-v5 report unexpectedly has scope %+v", args, got.Scope)
	}

	var gotRows []settingsExampleRow
	for _, row := range got.Changes {
		task := ""
		if row.Task != nil {
			task = *row.Task
		}
		before, after := "", ""
		if row.Before != nil {
			before = row.Before.Value
		}
		if row.After != nil {
			after = row.After.Value
		}
		gotRows = append(gotRows, settingsExampleRow{row.Manager, row.PackageFile, row.DepName, row.DisplayType(), task, before, after})
	}
	if !slices.Equal(gotRows, tc.rows) {
		t.Fatalf("%v: rows=%+v, want %+v; report=%s", args, gotRows, tc.rows, out.String())
	}

	var gotLocks []settingsExampleLockUpdate
	switch tc.schema {
	case 2:
		if got.MiseLock == nil {
			t.Fatalf("%v: missing fixed miseLock", args)
		}
		for _, update := range got.MiseLock.Updates {
			if update.Name != "node" || update.RequestedBefore != "22" || update.RequestedAfter != "22" || update.LockedBefore == update.LockedAfter {
				t.Fatalf("%v: unexpected fixed update %+v", args, update)
			}
			gotLocks = append(gotLocks, settingsExampleLockUpdate{got.MiseLock.Path, update.LockedBefore, update.LockedAfter})
		}
	case 3, 4, 5:
		for _, pair := range got.MisePairs {
			for _, update := range pair.Updates {
				if update.Name != "node" || update.Requested.Changed || update.Requested.Before != "22" || update.Requested.After != "22" || !update.Locked.Changed {
					t.Fatalf("%v: unexpected grouped update %+v", args, update)
				}
				gotLocks = append(gotLocks, settingsExampleLockUpdate{pair.LockPath, update.Locked.Before, update.Locked.After})
			}
		}
	}
	if !slices.Equal(gotLocks, tc.locks) {
		t.Fatalf("%v: grouped updates=%+v, want %+v", args, gotLocks, tc.locks)
	}
	if tc.schema == 4 && !slices.Equal(got.MiseLockDirs, tc.lockDirs) {
		t.Fatalf("%v: selected dirs=%v, want %v", args, got.MiseLockDirs, tc.lockDirs)
	}
}
