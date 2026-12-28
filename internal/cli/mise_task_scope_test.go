package cli

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/report"
)

func TestMiseTaskToolsEmptyReportScope(t *testing.T) {
	for _, mode := range []struct {
		name  string
		flags []string
	}{
		{"off", nil},
		{"fixed", []string{"--mise-lock"}},
		{"expanded", []string{"--mise-lock-expanded"}},
		{"directory", []string{"--mise-lock-expanded", "--mise-lock-dir", "env"}},
	} {
		for _, minimum := range []bool{false, true} {
			t.Run(mode.name+"/minimum="+map[bool]string{false: "off", true: "on"}[minimum], func(t *testing.T) {
				initTestRepository(t)
				if err := os.MkdirAll(".config/mise", 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll("env", 0700); err != nil {
					t.Fatal(err)
				}
				writeFile(t, ".config/mise/config.toml", []byte("[tools]\nnode = '22'\n"))
				writeFile(t, ".config/mise/mise.lock", []byte("lockfile_version = 4\n[[tools.node]]\nbackend = 'core:node'\nspecifiers = ['22']\nversion = '22.1.0'\n"))
				writeFile(t, "env/mise.toml", []byte("[tools]\nnode = '22'\n"))
				writeFile(t, "env/mise.lock", []byte("lockfile_version = 4\n[[tools.node]]\nbackend = 'core:node'\nspecifiers = ['22']\nversion = '22.1.0'\n"))
				writeFile(t, "unrelated", []byte("same\n"))
				testGit(t, "add", ".")
				commitRevision(t, "baseline")
				writeFile(t, "unrelated", []byte("changed\n"))
				testGit(t, "add", "unrelated")
				args := []string{"diff", "--staged", "--json", "--mise-task-tools"}
				args = append(args, mode.flags...)
				if minimum {
					args = append(args, "--mise-min-version")
				}
				var out, diag bytes.Buffer
				if code := Run(t.Context(), args, &out, &diag); code != 0 || diag.Len() != 0 {
					t.Fatalf("exit %d stdout %s stderr %s", code, out.String(), diag.String())
				}
				got, err := report.ReadJSON(out.Bytes())
				if err != nil || got.SchemaVersion != 5 || !got.Complete || len(got.Changes) != 0 || got.Scope == nil {
					t.Fatalf("invalid empty v5 report %s: %v", out.String(), err)
				}
				wantLock := "off"
				switch mode.name {
				case "fixed":
					wantLock = "fixed"
				case "expanded", "directory":
					wantLock = "expanded"
				}
				if !got.Scope.MiseTaskTools || got.Scope.MiseMinVersion != minimum || got.Scope.MiseLock != wantLock {
					t.Fatalf("scope %+v, want task=true min=%v lock=%s", got.Scope, minimum, wantLock)
				}
			})
		}
	}
}

func TestMiseTaskToolsConfigPrecedence(t *testing.T) {
	enabledSettings := settingsExample(t, "minimum-version-and-lockfiles")
	initTestRepository(t)
	if err := os.MkdirAll(".config/mise", 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, ".veerc.json", []byte(enabledSettings))
	writeFile(t, "mise.toml", []byte("min_version = '1.0.0'\n[tasks.build.tools]\nnode = '22'\n"))
	testGit(t, "add", ".")
	commitRevision(t, "baseline")
	writeFile(t, "mise.toml", []byte("min_version = '2.0.0'\n[tasks.build.tools]\nnode = '24'\n"))
	testGit(t, "add", "mise.toml")
	for _, tc := range []struct {
		name     string
		flags    []string
		min      bool
		lockMode string
	}{
		{"settings", nil, true, "expanded"},
		{"explicit lock", []string{"--mise-lock"}, true, "fixed"},
		{"explicit minimum only", []string{"--mise-min-version"}, true, "expanded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{"diff", "--staged", "--json", "--config", "--mise-task-tools"}
			args = append(args, tc.flags...)
			var out, diag bytes.Buffer
			if code := Run(t.Context(), args, &out, &diag); code != 0 || diag.Len() != 0 {
				t.Fatalf("exit %d stdout %s stderr %s", code, out.String(), diag.String())
			}
			got, err := report.ReadJSON(out.Bytes())
			if err != nil || got.Scope == nil || !got.Scope.MiseTaskTools || got.Scope.MiseMinVersion != tc.min || got.Scope.MiseLock != tc.lockMode {
				t.Fatalf("report %s: %v, scope %+v", out.String(), err, got.Scope)
			}
		})
	}
}

func TestMiseTaskToolsPartialGroupedLockReplay(t *testing.T) {
	initTestRepository(t)
	if err := os.MkdirAll(".config/mise", 0700); err != nil {
		t.Fatal(err)
	}
	const config = ".config/mise/config.toml"
	const lock = ".config/mise/mise.lock"
	writeFile(t, config, []byte("tools.node = '22'\n[tasks.build]\ntools = ['node']\n[tasks.test.tools]\nnode = { version = 22 }\n"))
	writeFile(t, lock, []byte("lockfile_version = 4\n[[tools.node]]\nbackend = 'core:node'\nspecifiers = ['22']\nversion = '22.1.0'\n"))
	testGit(t, "add", ".")
	commitRevision(t, "baseline")
	writeFile(t, config, []byte("tools.node = '23'\n[tasks.build]\ntools = ['node', 'go']\n[tasks.test.tools]\nnode = { version = 22 }\n"))
	writeFile(t, lock, []byte("lockfile_version = 4\n[[tools.node]]\nbackend = 'core:node'\nspecifiers = ['23']\nversion = '23.1.0'\n"))
	testGit(t, "add", config, lock)
	args := []string{"diff", "--staged", "--json", "--mise-task-tools", "--mise-lock"}
	var data, directText, directErr bytes.Buffer
	if code := Run(t.Context(), args, &data, &directErr); code != 1 || directErr.Len() != 0 {
		t.Fatalf("direct JSON exit %d stdout %s stderr %s", code, data.String(), directErr.String())
	}
	got, err := report.ReadJSON(data.Bytes())
	if err != nil || got.Complete || len(got.Changes) != 0 || len(got.Diagnostics) != 2 || got.MiseLock == nil || len(got.MiseLock.Updates) != 1 {
		t.Fatalf("partial grouped report %s: %v", data.String(), err)
	}
	if strings.Contains(got.Text(), "1 tool update") || strings.Contains(got.Text(), "changed requirement") {
		t.Fatalf("unexpected partial total: %s", got.Text())
	}
	directErr.Reset()
	if code := Run(t.Context(), []string{"diff", "--staged", "--mise-task-tools", "--mise-lock"}, &directText, &directErr); code != 1 || !strings.Contains(directText.String(), "23") || directErr.Len() == 0 {
		t.Fatalf("direct text exit %d stdout %s stderr %s", code, directText.String(), directErr.String())
	}
	for _, source := range []string{"file", "stdin"} {
		t.Run(source, func(t *testing.T) {
			t.Chdir(t.TempDir())
			t.Setenv("PATH", t.TempDir())
			var stdin strings.Reader
			if source == "stdin" {
				stdin.Reset(data.String())
			} else {
				writeFile(t, "saved.json", data.Bytes())
			}
			arg := "saved.json"
			if source == "stdin" {
				arg = "-"
			}
			var out, diag bytes.Buffer
			if code := runShow([]string{arg}, &stdin, &out, &diag); code != 1 || out.String() != directText.String() || diag.String() != directErr.String() {
				t.Fatalf("replay exit %d stdout %s stderr %s", code, out.String(), diag.String())
			}
		})
	}
}
