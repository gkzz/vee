package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/report"
)

func TestMiseTaskToolsStagedRevisionAndReplay(t *testing.T) {
	for _, mode := range []string{"staged", "revision"} {
		for _, direction := range []string{"forward", "reverse"} {
			t.Run(mode+"/"+direction, func(t *testing.T) {
				initTestRepository(t)
				before := "[tasks.\"test:install\".tools]\nnode = \"24.22.3\"\n"
				after := "[tasks.\"test:install\".tools]\nnode = \"24.24.0\"\n"
				beforeValue, afterValue := "24.22.3", "24.24.0"
				if direction == "reverse" {
					before, after = after, before
					beforeValue, afterValue = afterValue, beforeValue
				}
				writeFile(t, "mise.toml", []byte(before))
				testGit(t, "add", "mise.toml")
				commitRevision(t, "before")
				base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
				writeFile(t, "mise.toml", []byte(after))
				testGit(t, "add", "mise.toml")
				if mode == "revision" {
					commitRevision(t, "after")
				}
				target := "--staged"
				if mode == "revision" {
					target = base + "...HEAD"
				}
				got := checkTaskReplay(t, []string{"diff", "--mise-task-tools", target})
				if got.SchemaVersion != 5 || got.Scope == nil || !got.Scope.MiseTaskTools || got.Scope.MiseMinVersion || got.Scope.MiseLock != "off" || len(got.Changes) != 1 {
					t.Fatal(got)
				}
				row := got.Changes[0]
				want := report.VersionUpgrade
				if direction == "reverse" {
					want = report.VersionDowngrade
				}
				if row.Manager != "mise" || row.PackageFile != "mise.toml" || row.Task == nil || *row.Task != "test:install" || row.DepName != "node" || row.Before == nil || row.After == nil || row.Before.Value != beforeValue || row.After.Value != afterValue || row.VersionChange == nil || *row.VersionChange != want {
					t.Fatal(row)
				}
				if !strings.Contains(got.Text(), `task "test:install" tool "node"`) {
					t.Fatal(got.Text())
				}
			})
		}
	}
}

func TestTaskIdentityOrderAndRename(t *testing.T) {
	initTestRepository(t)
	const before = `tools.node="20"
tasks."build:web".tools.node="21"
tasks.build.tools."web:node"="22"
tasks.Build.tools.node="23"
`
	const after = `tools.node="24"
tasks."build:web".tools.node="25"
tasks."build".tools."web:node"="26"
tasks.Renamed.tools.node="23"
`
	stageMiseDirectorySnapshot(t, nil, map[string]string{"mise.toml": before, "a/mise.toml": before})
	commitRevision(t, "baseline")
	stageMiseDirectorySnapshot(t, nil, map[string]string{"mise.toml": after, "a/mise.toml": after})
	got := checkTaskReplay(t, []string{"diff", "--staged", "--mise-task-tools"})
	if len(got.Changes) != 10 || got.Changes[0].Task != nil || got.Changes[1].Task != nil {
		t.Fatal(got)
	}
	for i, path := range []string{"a/mise.toml", "mise.toml"} {
		for j, name := range []string{"Build", "Renamed", "build", "build:web"} {
			row := got.Changes[2+i*4+j]
			want := []report.ChangeType{report.ChangeRemoved, report.ChangeAdded, report.ChangeModified, report.ChangeModified}[j]
			if row.PackageFile != path || row.Task == nil || *row.Task != name || row.ChangeType != want {
				t.Fatal(row)
			}
		}
	}
	for _, label := range []string{`task "build:web" tool "node"`, `task "build" tool "web:node"`} {
		if strings.Count(got.Text(), label) != 2 {
			t.Fatal(got.Text())
		}
	}
}

func TestTaskCommandsAndTemplatesRemainLiteral(t *testing.T) {
	initTestRepository(t)
	writeFile(t, "mise.toml", []byte(`tasks.build.tools.node="22"`))
	testGit(t, "add", "mise.toml")
	commitRevision(t, "baseline")
	const literal = `{{exec(command="touch executed")}}`
	writeFile(t, "mise.toml", []byte("[tasks.build]\nrun='touch executed'\ntools.node='"+literal+"'\n"))
	testGit(t, "add", "mise.toml")
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "mise"), []byte("#!/bin/sh\ntouch executed\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	got := checkTaskReplay(t, []string{"diff", "--staged", "--mise-task-tools"})
	if len(got.Changes) != 1 || got.Changes[0].After == nil || got.Changes[0].After.Value != literal {
		t.Fatal(got)
	}
	if _, err := os.Stat("executed"); !os.IsNotExist(err) {
		t.Fatal("unexpected execution", err)
	}
}

func TestTaskDiagnosticLimitAcrossFiles(t *testing.T) {
	var config strings.Builder
	config.WriteString("[tasks." + strings.Repeat("a", 64<<10) + ".tools]\n")
	for i := 0; i < 256; i++ {
		fmt.Fprintf(&config, "tool%d=false\n", i)
	}
	initTestRepository(t)
	testGit(t, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "baseline")
	testGit(t, "branch", "baseline", "HEAD")
	stageMiseDirectorySnapshot(t, nil, map[string]string{"mise.toml": config.String(), "sub/mise.toml": config.String()})
	for _, args := range [][]string{{"diff", "--staged", "--mise-task-tools", "--json"}, {"diff", "baseline...HEAD", "--mise-task-tools"}} {
		if args[1] != "--staged" {
			commitRevision(t, "task changes")
		}
		var out, diag bytes.Buffer
		if code := Run(t.Context(), args, &out, &diag); code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), "32 MiB") {
			t.Fatalf("exit %d stdout bytes %d stderr bytes %d", code, out.Len(), diag.Len())
		}
	}
}
