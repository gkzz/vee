//go:build linux

package github

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiffActionV5TaskSummary(t *testing.T) {
	f := newDiffActionFixture(t)
	git, write := miseSummaryFiles(t, f)
	snapshot := func(request, lint, locked string) string {
		t.Helper()
		write(".config/mise/config.toml", fmt.Sprintf(`tools.node = "22"
tasks."test:install".tools.node = %s
tasks.lint.tools.node = %q
`, request, lint))
		write(".config/mise/mise.lock", fmt.Sprintf(`lockfile_version=4
[[tools.node]]
backend="core:node"
specifiers=["22"]
version=%q
`, locked))
		git("add", ".config/mise")
		git("commit", "--allow-empty", "-qm", "task snapshot")
		return git("rev-parse", "HEAD")
	}
	const settings = ".config/mise/review settings.json"
	write(settings, `{"managers":{"mise":{"taskTools":{"enabled":true}}}}`)
	base := snapshot(`"22.0.0"`, "22.0.0", "22.1.0")
	write(settings, "{}")
	emptyHead := snapshot(`"22.0.0"`, "22.0.0", "22.1.0")
	taskHead := snapshot(`"23.0.0"`, "22.0.0", "22.1.0")
	unsupportedHead := snapshot(`["22"]`, "22.0.0", "22.1.0")
	lockTaskHead := snapshot(`"23.0.0"`, "22.0.0", "22.2.0")
	partialHead := snapshot(`["22"]`, "23.0.0", "22.1.0")
	cases := []struct {
		name, head    string
		enabled, lock bool
		status        int
		want, absent  []string
	}{
		{"disabled", taskHead, false, false, 0, []string{"No changes detected"}, []string{"test:install", "task tools enabled", "task tool checks are enabled"}},
		{"task", taskHead, true, false, 0, []string{`task "test:install" tool "node"`, "22.0.0 → 23.0.0", "1 changed requirement"}, nil},
		{"empty", emptyHead, true, false, 0, []string{"No changes detected in the enabled checks.", "mise task tool checks are enabled", "minimum version checks are disabled"}, nil},
		{"unsupported", unsupportedHead, true, false, 1, []string{"Comparison incomplete. No changes confirmed.", "diagnostics"}, []string{"No changes detected", "changed requirement"}},
		{"lock_and_task", lockTaskHead, true, true, 0, []string{"22.1.0 → 22.2.0", "22 (unchanged)", "test:install", "22.0.0 → 23.0.0", "1 tool update, 1 changed requirement"}, nil},
		{"partial", partialHead, true, false, 1, []string{"Comparison incomplete", "diagnostics", `task "lint" tool "node"`, "22.0.0 → 23.0.0"}, []string{"changed requirement", "No changes"}},
	}
	modes := []struct{ name, runner, writer string }{{"built_in", diffActionRunner, ""}, {"go_external", diffActionRunner, diffActionSummary}, {"bash_external", "", diffActionSummary}}
	for _, tc := range cases {
		var previous string
		for _, mode := range modes {
			// Compare configured and explicit selection across execution paths.
			path := ""
			if tc.enabled && mode.name != "built_in" {
				path = settings
			}
			t.Run(tc.name+"/"+mode.name, func(t *testing.T) {
				summary, outputs := filepath.Join(t.TempDir(), "summary"), filepath.Join(t.TempDir(), "outputs")
				log, status := f.invoke(t, mode.runner, map[string]string{
					"VEE_PATH": diffActionCLI, "BASE_SHA": base, "HEAD_SHA": tc.head,
					"MISE_MIN_VERSION": "false", "CONFIG_PATH": path, "MISE_TASK_TOOLS": fmt.Sprintf("%t", tc.enabled && path == ""), "MISE_LOCK": fmt.Sprintf("%t", tc.lock),
					"JOB_SUMMARY": "true", "VEE_GITHUB_SUMMARY": mode.writer,
					"GITHUB_STEP_SUMMARY": summary, "GITHUB_OUTPUT": outputs,
				})
				wantStatus := fmt.Sprintf("diff-status=%d\nshow-status=%d\n", tc.status, tc.status)
				if status != tc.status || readDiffActionFile(t, outputs, true) != wantStatus {
					t.Fatalf("status=%d, outputs=%q, log=%s", status, readDiffActionFile(t, outputs, true), log)
				}
				got := readDiffActionFile(t, summary, true)
				if tc.enabled && !strings.Contains(got, "task tools enabled") {
					t.Errorf("missing v5 scope: %s", got)
				}
				if previous != "" && got != previous {
					t.Errorf("summaries differ: %q and %q", previous, got)
				}
				previous = got
				for _, text := range tc.want {
					if !strings.Contains(got, text) {
						t.Errorf("summary missing %q: %s", text, got)
					}
				}
				for _, text := range tc.absent {
					if strings.Contains(got, text) {
						t.Errorf("summary unexpectedly contains %q: %s", text, got)
					}
				}
			})
		}
	}
}

func TestDiffActionMiseTaskToolsFlag(t *testing.T) {
	modes := []struct {
		name   string
		runner string
	}{{"runner", diffActionRunner}, {"external_vee", ""}}
	cases := []struct {
		name, value string
		wantFlag    bool
	}{
		{"enabled", "true", true},
		{"disabled", "false", false},
	}
	for _, mode := range modes {
		for _, tc := range cases {
			t.Run(mode.name+"/"+tc.name, func(t *testing.T) {
				f := newDiffActionFixture(t)
				report := `{"schemaVersion":1,"complete":true,"changes":[],"diagnostics":[]}`
				if tc.wantFlag {
					report = `{"schemaVersion":5,"complete":true,"scope":{"miseTaskTools":true,"miseMinVersion":false,"miseLock":"off"},"changes":[],"diagnostics":[]}`
				}
				_, status := f.invoke(t, mode.runner, map[string]string{
					"MISE_TASK_TOOLS": tc.value,
					"REPORT":          report,
					"DIFF":            "0", "SHOW": "0",
				})
				if status != 0 {
					t.Fatalf("action failed: %d", status)
				}
				calls := strings.Join(readDiffActionLines(t, filepath.Join(f.root, "calls")), " ")
				gotFlag := strings.Contains(calls, "--mise-task-tools")
				if gotFlag != tc.wantFlag {
					t.Fatalf("calls %q, flag present %t, want %t", calls, gotFlag, tc.wantFlag)
				}
			})
		}

		t.Run(mode.name+"/invalid", func(t *testing.T) {
			f := newDiffActionFixture(t)
			_, status := f.invoke(t, mode.runner, map[string]string{"MISE_TASK_TOOLS": "yes"})
			if status != 1 {
				t.Fatalf("invalid input status=%d, want 1", status)
			}
			if calls := readDiffActionFile(t, filepath.Join(f.root, "calls"), false); calls != "" {
				t.Fatalf("vee CLI was called for invalid input: %q", calls)
			}
		})

		t.Run(mode.name+"/unset_defaults_false", func(t *testing.T) {
			f := newDiffActionFixture(t)
			delete(f.env, "MISE_TASK_TOOLS")
			_, status := f.invoke(t, mode.runner, map[string]string{
				"REPORT": `{"schemaVersion":1,"complete":true,"changes":[],"diagnostics":[]}`,
				"DIFF":   "0", "SHOW": "0",
			})
			if status != 0 {
				t.Fatalf("action failed: %d", status)
			}
			calls := strings.Join(readDiffActionLines(t, filepath.Join(f.root, "calls")), " ")
			if strings.Contains(calls, "--mise-task-tools") {
				t.Fatalf("unset input enabled task comparison: %q", calls)
			}
		})
	}
}
