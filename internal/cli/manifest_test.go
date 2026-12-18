package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func stageFiles(t *testing.T, files map[string]string) {
	t.Helper()
	for name, content := range files {
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		writeFile(t, name, []byte(content))
		testGit(t, "add", "--", name)
	}
}

func TestMoveCorrespondence(t *testing.T) {
	const app = "module example.org/app\nrequire example.org/lib v1.0.0\n"
	const other = "module example.org/other\nrequire example.org/dep v1.0.0\n"
	for _, scenario := range []string{"gitlink", "file before", "file after", "intent to add", "unchanged duplicate", "two sources", "two destinations", "independent moves", "unknown identity", "malformed requirement", "malformed block", "workspace", "symlink"} {
		t.Run(scenario, func(t *testing.T) {
			initTestRepository(t)
			stageFiles(t, map[string]string{"old/go.mod": app})
			commitRevision(t, "initial")
			before := map[string]string{}
			after := map[string]string{"new/go.mod": app}
			ambiguous := true
			switch scenario {
			case "gitlink":
				head := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
				testGit(t, "update-index", "--add", "--cacheinfo", "160000,"+head+",new")
			case "file before":
				before["new"] = "file"
			case "file after":
				after["old"] = "file"
			case "intent to add":
				ambiguous = false
			case "unchanged duplicate":
				before["duplicate/go.mod"] = app
			case "two sources":
				before["second/go.mod"] = app
			case "two destinations":
				after["second/go.mod"] = app
			case "independent moves":
				before["second/go.mod"] = other
				after["third/go.mod"] = other
				ambiguous = false
			case "unknown identity":
				before["other/go.mod"] = "module example.org/other\nmodule example.org/app\n"
			case "malformed requirement":
				before["other/go.mod"] = "module example.org/other\nrequire malformed\n"
				ambiguous = false
			case "malformed block":
				before["other/go.mod"] = "require (\n malformed\n)\nmodule (\n require // module path\n)\n"
				ambiguous = false
			case "workspace":
				before["go.work"] = "go 1.24.0\nuse ./old\n"
				ambiguous = false
			}
			stageFiles(t, before)
			if len(before) > 0 || scenario == "gitlink" {
				commitRevision(t, "baseline")
			}
			testGit(t, "rm", "old/go.mod")
			switch scenario {
			case "gitlink":
				testGit(t, "update-index", "--force-remove", "--", "new")
			case "file before":
				testGit(t, "rm", "new")
			case "two sources", "independent moves":
				testGit(t, "rm", "second/go.mod")
			case "symlink":
				if err := os.Symlink("new", "old"); err != nil {
					t.Fatal(err)
				}
				testGit(t, "add", "old")
			}
			stageFiles(t, after)
			if ambiguous {
				diag := checkDiff(t, 1, "Comparison incomplete\n")
				paths := []string{"new/go.mod", "old/go.mod"}
				if scenario == "two sources" || scenario == "two destinations" {
					paths = append(paths, "second/go.mod")
					checkDiffJSON(t, 1, `{"schema_version":1,"complete":false,"changes":[],"diagnostics":[
						{"manifest":"new/go.mod","code":"ambiguous_manifest_move"},
						{"manifest":"old/go.mod","code":"ambiguous_manifest_move"},
						{"manifest":"second/go.mod","code":"ambiguous_manifest_move"}
					]}`)
				}
				for _, path := range paths {
					if !strings.Contains(diag, path+": ambiguous manifest move") {
						t.Fatal(diag)
					}
				}
				return
			}
			checkDiff(t, 0, "No Go requirement changes.\n")
			if scenario == "intent to add" {
				writeFile(t, "old", []byte("unstaged file\n"))
				testGit(t, "add", "-N", "--", "old")
				stageFiles(t, map[string]string{"unrelated.txt": "unrelated"})
				checkDiff(t, 0, "No Go requirement changes.\n")
			}
		})
	}
}
