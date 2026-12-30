//go:build linux

package github

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func miseSummaryFiles(t *testing.T, f diffActionFixture) (func(...string) string, func(string, string)) {
	t.Helper()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = f.root
		cmd.Env = envSlice(f.env)
		cmd.Env = append(cmd.Env, "PATH="+os.Getenv("PATH"))
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(f.root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return git, write
}

func TestDiffActionV4Summary(t *testing.T) {
	f := newDiffActionFixture(t)
	git, write := miseSummaryFiles(t, f)
	const dir = "apps/web blue"
	const lock = "lockfile_version=4\n[[tools.node]]\nbackend='core:node'\nspecifiers=['22']\nversion="
	for _, d := range []string{dir, "apps/broken"} {
		write(d+"/mise.toml", "tools.node='22'")
		write(d+"/mise.lock", lock+"'22.13.0'")
	}
	write("apps/unlocked/mise.toml", "tools.node='22'")
	git("add", "apps")
	git("commit", "-qm", "base pairs")
	base := git("rev-parse", "HEAD")
	git("commit", "--allow-empty", "-qm", "no dependency changes")
	empty := git("rev-parse", "HEAD")
	write(dir+"/mise.lock", lock+"'22.14.0'")
	write("apps/broken/mise.lock", "[invalid")
	write("apps/unlocked/mise.toml", "# comment\ntools.node='22'")
	git("commit", "-qam", "update locks")
	head := git("rev-parse", "HEAD")
	for _, tc := range []struct {
		name, dirs, head string
		status           int
		want             []string
	}{
		{"empty", dir, empty, 0, []string{"No changes detected", "selected directories", dir}},
		{"lock_only", dir, head, 0, []string{dir + "/mise.lock", "22.13.0 → 22.14.0", "1 tool update"}},
		{"unavailable", "apps/unlocked", head, 0, []string{"Lock data was unavailable", "apps/unlocked"}},
		{"missing", "apps/missing", head, 1, []string{"Comparison incomplete. No changes confirmed.", "apps/missing"}},
		{"partial", dir + "\napps/broken", head, 1, []string{"Comparison incomplete", "apps/broken/mise.lock", "22.13.0 → 22.14.0"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var previous string
			for _, mode := range []struct{ name, runner, writer string }{{"built_in", diffActionRunner, ""}, {"go", diffActionRunner, diffActionSummary}, {"bash", "", diffActionSummary}} {
				t.Run(mode.name, func(t *testing.T) {
					tmp := t.TempDir()
					summary, outputs := filepath.Join(tmp, "summary"), filepath.Join(tmp, "outputs")
					if err := os.WriteFile(summary, []byte("existing\n"), 0600); err != nil {
						t.Fatal(err)
					}
					log, status := f.invoke(t, mode.runner, map[string]string{
						"VEE_PATH": diffActionCLI, "BASE_SHA": base, "HEAD_SHA": tc.head,
						"MISE_LOCK": "false", "MISE_LOCK_EXPANDED": "true", "MISE_LOCK_DIRS": tc.dirs,
						"JOB_SUMMARY": "true", "VEE_GITHUB_SUMMARY": mode.writer, "GITHUB_STEP_SUMMARY": summary, "GITHUB_OUTPUT": outputs,
					})
					want := fmt.Sprintf("diff-status=%d\nshow-status=%d\n", tc.status, tc.status)
					if status != tc.status || readDiffActionFile(t, outputs, true) != want {
						t.Fatalf("status %d, log %s", status, log)
					}
					if strings.Count(log, "Selected mise lock directories:") != 1 || strings.Contains(log, "**") {
						t.Errorf("unexpected replay or Markdown in log: %s", log)
					}
					if tc.name == "empty" || tc.name == "unavailable" {
						for _, hint := range []string{"Go requirements", "npm dependencies and devDependencies", "selected directories", "Expected an update?"} {
							if !strings.Contains(log, hint) {
								t.Errorf("missing %q in log: %s", hint, log)
							}
						}
					} else if strings.Contains(log, "Expected an update?") {
						t.Errorf("unexpected empty review: %s", log)
					}
					if tc.status != 0 && !strings.Contains(log, "diagnostics") || tc.name == "unavailable" && !strings.Contains(log, "Lock data was unavailable") {
						t.Errorf("missing guidance: %s", log)
					}
					got := readDiffActionFile(t, summary, true)
					if tc.name == "lock_only" {
						for _, text := range []string{log, got} {
							if strings.Count(text, "1 tool update") != 1 || strings.Count(text, "22.13.0 → 22.14.0") != 1 {
								t.Errorf("expected one grouped update and one total: %s", text)
							}
						}
					}
					if !strings.HasPrefix(got, "existing\n") || strings.Count(got, "### Dependency review") != 1 {
						t.Fatal(got)
					}
					for _, s := range append(tc.want, "Selected mise lock directories:") {
						if !strings.Contains(got, s) {
							t.Errorf("missing %q in %s", s, got)
						}
					}
					if tc.name != "empty" && tc.name != "unavailable" && strings.Contains(got, "No changes detected") || tc.status != 0 && strings.Contains(got, "tool update") {
						t.Errorf("misleading summary: %s", got)
					}
					if previous != "" && previous != got {
						t.Errorf("different summaries: %q and %q", previous, got)
					}
					previous = got
				})
			}
		})
	}
}

func TestConfiguredMinimumSummary(t *testing.T) {
	f := newDiffActionFixture(t)
	git, write := miseSummaryFiles(t, f)
	write(".veerc.json", `{"managers":{"mise":{"minVersion":{"enabled":true}}}}`)
	git("add", ".veerc.json")
	git("commit", "-qm", "enable minimum version checks")
	base := git("rev-parse", "HEAD")
	git("commit", "--allow-empty", "-qm", "no changes")
	head := git("rev-parse", "HEAD")
	cache, err := exec.Command("go", "env", "GOCACHE", "GOMODCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	paths := strings.Split(strings.TrimSpace(string(cache)), "\n")
	if len(paths) != 2 {
		t.Fatalf("unexpected cache paths: %q", cache)
	}
	for _, tc := range []struct {
		name, runner, cli, writer string
		taskTools, minimum        bool
	}{
		{"source", "", "", "", false, false},
		{"prebuilt", "", diffActionCLI, diffActionSummary, false, false},
		{"runner_external", diffActionRunner, diffActionCLI, diffActionSummary, false, false},
		{"recorded_scope", "", diffActionCLI, diffActionSummary, true, false},
		{"explicit_flag", diffActionRunner, diffActionCLI, "", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			summary := filepath.Join(t.TempDir(), "summary")
			log, status := f.invoke(t, tc.runner, map[string]string{
				"BASE_SHA": base, "HEAD_SHA": head, "CONFIG_PATH": ".veerc.json",
				"MISE_MIN_VERSION": fmt.Sprint(tc.minimum), "MISE_LOCK": "false",
				"MISE_TASK_TOOLS": fmt.Sprint(tc.taskTools),
				"JOB_SUMMARY":     "true", "GITHUB_STEP_SUMMARY": summary,
				"VEE_PATH": tc.cli, "VEE_GITHUB_SUMMARY": tc.writer,
				"GOCACHE": paths[0], "GOMODCACHE": paths[1],
			})
			if status != 0 {
				t.Fatal(log)
			}
			for _, text := range []string{log, readDiffActionFile(t, summary, true)} {
				wantEnabled := tc.taskTools || tc.minimum
				if !strings.Contains(text, "No changes detected in the enabled checks") ||
					strings.Contains(text, "minimum version checks are disabled") ||
					strings.Contains(text, "minimum version checks are enabled") != wantEnabled {
					t.Errorf("unexpected review context: %s", text)
				}
			}
		})
	}
}
