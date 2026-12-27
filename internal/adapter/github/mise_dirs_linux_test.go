//go:build linux

package github

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDiffActionExpandedMiseLockDirectories(t *testing.T) {
	modes := []struct {
		name   string
		runner string
	}{{"runner", diffActionRunner}, {"external_vee", ""}}

	for _, mode := range modes {
		t.Run(mode.name, func(t *testing.T) {
			f := newDiffActionFixture(t)
			first := "apps/web with spaces"
			second := "services/api's[blue]"
			log, status := f.invoke(t, mode.runner, map[string]string{
				"MISE_LOCK": "false", "MISE_LOCK_EXPANDED": "true",
				"MISE_LOCK_DIRS": first + "\r\n" + second + "\r\n",
				"REPORT":         `{"schemaVersion":4,"complete":true,"changes":[],"diagnostics":[],"miseLockDirs":["apps/web with spaces","services/api's[blue]"],"misePairs":[]}`,
				"DIFF":           "0", "SHOW": "0",
			})
			if status != 0 {
				t.Fatalf("action failed: %d", status)
			}
			wantLog := `--mise-lock-dir $'apps/web with spaces' --mise-lock-dir $'services/api\'s[blue]'`
			if mode.runner == "" {
				wantLog = `--mise-lock-dir apps/web\ with\ spaces --mise-lock-dir services/api\'s\[blue\]`
			}
			if !strings.Contains(log, wantLog+" --json exited with 0") {
				t.Fatalf("ambiguous arguments in log: %q", log)
			}
			calls := readDiffActionLines(t, filepath.Join(f.root, "calls"))
			want := []string{
				"diff", f.base + "..." + f.head,
				"--mise-min-version", "--mise-lock-expanded",
				"--mise-lock-dir", first, "--mise-lock-dir", second, "--json",
			}
			if len(calls) < len(want) || !reflect.DeepEqual(calls[:len(want)], want) {
				t.Fatalf("diff arguments %q, want prefix %q", calls, want)
			}
		})

		t.Run(mode.name+"/bare_carriage_return", func(t *testing.T) {
			f := newDiffActionFixture(t)
			// The CLI must see the control character so it can reject the path.
			log, _ := f.invoke(t, mode.runner, map[string]string{
				"MISE_LOCK": "false", "MISE_LOCK_EXPANDED": "true",
				"MISE_LOCK_DIRS": "apps/web\r", "DIFF": "2", "SHOW": "0", "REPORT": "",
			})
			if strings.Contains(log, "\r") || !strings.Contains(log, `--mise-lock-dir $'apps/web\r' --json exited with 2`) {
				t.Fatalf("expected escaped carriage return: %q", log)
			}
			calls := readDiffActionFile(t, f.env["CALLS"], true)
			if !strings.Contains(calls, "--mise-lock-dir\napps/web\r\n--json\n") {
				t.Fatalf("unexpected arguments %q", calls)
			}
		})

		t.Run(mode.name+"/expanded_without_directories", func(t *testing.T) {
			f := newDiffActionFixture(t)
			_, status := f.invoke(t, mode.runner, map[string]string{
				"MISE_LOCK": "false", "MISE_LOCK_EXPANDED": "true", "MISE_LOCK_DIRS": "",
				"REPORT": `{"schemaVersion":3,"complete":true,"changes":[],"diagnostics":[],"misePairs":[]}`,
				"DIFF":   "0", "SHOW": "0",
			})
			if status != 0 {
				t.Fatalf("action failed: %d", status)
			}
			calls := readDiffActionLines(t, filepath.Join(f.root, "calls"))
			if len(calls) < 5 || !reflect.DeepEqual(calls[:5], []string{
				"diff", f.base + "..." + f.head, "--mise-min-version", "--mise-lock-expanded", "--json",
			}) {
				t.Fatalf("expanded arguments %q", calls)
			}
		})
	}
}

func TestDiffActionInvalidExpandedMiseLockInputsAreSkipped(t *testing.T) {
	modes := []struct {
		name   string
		runner string
	}{{"runner", diffActionRunner}, {"external_vee", ""}}
	cases := []struct {
		name string
		env  map[string]string
	}{
		{"invalid_expanded_boolean", map[string]string{"MISE_LOCK_EXPANDED": "yes"}},
		{"invalid_existing_boolean", map[string]string{"MISE_LOCK": "yes"}},
		{"expanded_conflicts_with_fixed_lock", map[string]string{
			"MISE_LOCK": "true", "MISE_LOCK_EXPANDED": "true",
		}},
		{"directory_requires_expanded", map[string]string{
			"MISE_LOCK": "false", "MISE_LOCK_DIRS": "apps/web",
		}},
		{"interior_blank_directory", map[string]string{
			"MISE_LOCK": "false", "MISE_LOCK_EXPANDED": "true",
			"MISE_LOCK_DIRS": "apps/web\n\nservices/api",
		}},
	}

	for _, mode := range modes {
		for _, tc := range cases {
			t.Run(mode.name+"/"+tc.name, func(t *testing.T) {
				f := newDiffActionFixture(t)
				enableSetupSummary(t, f)
				_, status := f.invoke(t, mode.runner, tc.env)
				checkSetupSummary(t, f)
				if status != 1 {
					t.Fatal("invalid input was accepted")
				}
				if calls := readDiffActionFile(t, filepath.Join(f.root, "calls"), false); calls != "" {
					t.Fatalf("vee CLI was called for invalid input: %q", calls)
				}
				if got := readDiffActionFile(t, f.env["GITHUB_OUTPUT"], true); got != "diff-status=skipped\nshow-status=skipped\n" {
					t.Fatalf("unexpected outputs: %q", got)
				}
			})
		}
	}
}
