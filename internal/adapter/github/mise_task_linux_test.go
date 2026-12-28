//go:build linux

package github

import (
	"path/filepath"
	"strings"
	"testing"
)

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
				_, status := f.invoke(t, mode.runner, map[string]string{
					"MISE_TASK_TOOLS": tc.value,
					"REPORT":          `{"schemaVersion":1,"complete":true,"changes":[],"diagnostics":[]}`,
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
