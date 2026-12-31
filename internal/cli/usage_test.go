package cli

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestDispatchWithoutGit(t *testing.T) {
	t.Chdir(t.TempDir())
	installGitWrapper(t, "touch called; exit 99")
	const root = "Usage: vee <command> [arguments]\n\nCommands:\n  config  Check project settings\n  diff    Compare dependency declarations\n  show    Display a saved JSON v1, v2, v3, v4 or v5 report\n"
	const diff = "Usage: vee diff --staged [--json]\n       vee diff --json --staged\n       vee diff A...B [--json]\n       vee diff --json A...B\n       Add --mise-task-tools to compare task tools and record enabled checks (JSON v5).\n       Add --mise-min-version before or after the target to compare the minimum required mise version.\n       Choose at most one lock option:\n         --mise-lock           .config/mise/config.toml + .config/mise/mise.lock (JSON v2)\n         --mise-lock-expanded  The fixed pair plus root mise.lock with mise.toml or .mise.toml (JSON v3)\n       Repeat --mise-lock-dir DIR with --mise-lock-expanded to add adjacent pairs (JSON v4).\n       Add --config to read .veerc.json from HEAD (--staged) or the merge base (A...B).\n       Use --config-path PATH instead to require a repository-relative settings file.\n       Add --github-actions for workflow steps or --dockerfile for base images (text only).\n       Explicit flags override settings. Enabled lockfile settings select expanded scope.\n       Add --dry-run to list planned checks without comparing files (text only).\n       Text is the default. Add --json for JSON (v1 by default).\n"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-h"}, root}, {[]string{"--help"}, root}, {[]string{"diff", "-h"}, diff}, {[]string{"diff", "--help"}, diff},
	} {
		var out, diag bytes.Buffer
		if code := Run(t.Context(), tc.args, &out, &diag); code != 0 || out.String() != tc.want || diag.Len() != 0 {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", tc.args, code, out.String(), diag.String())
		}
		if code := Run(t.Context(), tc.args, &shortFailWriter{}, &diag); code != 1 {
			t.Errorf("%v: write failure returned %d", tc.args, code)
		}
	}
	for _, args := range [][]string{
		{"diff", "--config", "HEAD...HEAD", "--config"},
		{"diff", "--config", "--staged", "--config"}, {"diff", "--config=true", "--staged"},
		{"diff", "--no-config", "--staged"}, {"diff", "--config", "--staged", "--mise-lock", "--mise-lock-expanded"},
		{"diff", "--config", ".veerc.json", "--staged"},
		{"diff", "--staged", "--config-path"}, {"diff", "--staged", "--config-path", ""},
		{"diff", "--staged", "--config-path", "/tmp/settings"},
		{"diff", "--staged", "--config-path", "a/../settings"},
		{"diff", "--staged", "--config-path", "a", "--config-path", "b"},
		{"diff", "--staged", "--config-path", "a", "--config"},
		{"diff", "--staged", "--config", "--config-path", "a"},
		{"diff", "--mise-lock-expanded", "--staged", "--mise-lock"},
		{"diff", "--mise-lock", "HEAD...HEAD", "--mise-lock-expanded"},
		{"diff", "--mise-lock-expanded", "--staged", "--mise-lock-expanded"},
		{"diff", "--mise-lock-expanded=true", "--staged"},
		{"diff", "--mise-lock", "--staged", "--mise-lock"}, {"diff", "--mise-lock=true", "--staged"},
		{"diff", "--mise-task-tools", "--staged", "--mise-task-tools"}, {"diff", "--mise-task-tools=true", "--staged"},
		{"diff", "--mise-min-version", "--staged", "--mise-min-version"},
		{"diff", "-mise-min-version", "--staged"}, {"diff", "--mise-min-version=true", "--staged"},
		{"diff", "--help", "--mise-min-version"}, {"diff", "--mise-min-version", "--help"},
		nil, {"review", "--staged"}, {"sync", "--from", "unused"}, {"evidence", "go"}, {"unknown"}, {"--help", "extra"},
		{"diff"}, {"diff", "--help", "extra"}, {"diff", "--unknown", "--help"}, {"diff", "--invalid"},
		{"diff", "--staged", "-json"}, {"diff", "--staged", "--json=false"}, {"diff", "--staged", "--json=true"},
		{"diff", "--staged", "--json", "--json"}, {"diff", "--json", "HEAD...HEAD", "--json"}, {"diff", "--staged", "--staged"},
		{"diff", "--json", "--help"}, {"diff", "--json", "--staged", "HEAD...HEAD"},
	} {
		usage := root
		if len(args) > 0 && args[0] == "diff" {
			usage = diff
		}
		var out, diag bytes.Buffer
		code := Run(t.Context(), args, &out, &diag)
		msg, rest, _ := strings.Cut(diag.String(), "\n")
		if code != 2 || out.Len() != 0 || !strings.HasPrefix(msg, "Error: ") || rest != usage {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out.String(), diag.String())
		}
		if code := Run(t.Context(), args, &out, &shortFailWriter{}); code != 1 {
			t.Errorf("%v: write failure returned %d", args, code)
		}
	}
	if _, err := os.Stat("called"); !os.IsNotExist(err) {
		t.Fatalf("unexpected Git invocation: %v", err)
	}
}

func TestJSONOptionOrder(t *testing.T) {
	testAddedRepository(t)
	for _, operand := range []string{"HEAD...HEAD", "--staged"} {
		var want string
		for _, args := range [][]string{{"diff", operand, "--json"}, {"diff", "--json", operand}} {
			var out, diag bytes.Buffer
			if code := Run(t.Context(), args, &out, &diag); code != 0 || diag.Len() != 0 || !strings.Contains(out.String(), `"complete":true`) {
				t.Fatalf("%v: exit %d, stdout %q, stderr %q", args, code, out.String(), diag.String())
			}
			if want != "" && out.String() != want {
				t.Fatalf("%v: %q, want %q", args, out.String(), want)
			}
			want = out.String()
		}
	}
}

func TestCommandSpecificUsageErrors(t *testing.T) {
	for _, tc := range []struct {
		name          string
		args          []string
		reason, usage string
	}{
		{"root help with extra argument", []string{"--help", "extra"}, "help must be used alone", rootUsage},
		{"diff unknown option before help", []string{"diff", "--unknown", "--help"}, "invalid diff option", diffUsage},
		{"diff help before unknown option", []string{"diff", "--help", "--unknown"}, "help must be used alone", diffUsage},
		{"diff duplicate option before help", []string{"diff", "--mise-min-version", "--mise-min-version", "--help"}, "duplicate --mise-min-version option", diffUsage},
		{"show help with report path", []string{"show", "--help", "report.json"}, "expected one report path or - for standard input", showUsage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			installGitWrapper(t, "touch called; exit 99")

			var out, diag bytes.Buffer
			want := "Error: " + tc.reason + "\n" + tc.usage + "\n"
			if code := Run(t.Context(), tc.args, &out, &diag); code != 2 || out.Len() != 0 || diag.String() != want {
				t.Errorf("%v: exit %d, stdout %q, stderr %q, want %q on stderr", tc.args, code, out.String(), diag.String(), want)
			}
			if _, err := os.Stat("called"); !os.IsNotExist(err) {
				t.Errorf("unexpected Git invocation: %v", err)
			}
		})
	}
}
