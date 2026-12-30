//go:build !private

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestActionEntryPoint(t *testing.T) {
	action, err := filepath.Abs("../../../.github/actions/vee-pnpm-experimental")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(action, "action.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Runs struct {
			Steps []struct{ Run string }
		}
	}
	if err := yaml.Unmarshal(data, &config); err != nil || len(config.Runs.Steps) != 1 {
		t.Fatalf("expected one action step: %v", err)
	}

	repo, commit := actionFixture(t)
	actionGit(t, repo, "rm", "pnpm-lock.yaml")
	missing := snapshot(t, repo)
	actionGit(t, repo, "rm", "package.json")
	empty := snapshot(t, repo)
	writeInput(t, repo, "package.json", "{}")
	writeInput(t, repo, "pnpm-lock.yaml", historyLock)
	base := snapshot(t, repo)
	writeInput(t, repo, "tests/package.json", "{}")
	partial := snapshot(t, repo)
	unknown := strings.Repeat("0", 40)
	run := func(base, head, counts, summary string) *exec.Cmd {
		cmd := exec.Command("bash", "-eo", "pipefail", "-c", config.Runs.Steps[0].Run)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "GOPROXY=off", "GOSUMDB=off", "REPO=",
			"GITHUB_WORKSPACE="+repo, "GITHUB_ACTION_PATH="+action, "GITHUB_STEP_SUMMARY="+summary,
			"BASE="+base, "HEAD_SHA="+head, "SHOW_COUNTS="+counts)
		return cmd
	}
	for _, tc := range []struct {
		base, head, counts string
		code               int
		want, log          string
	}{
		{commit, commit, "false", 0, "All reachable dependency paths in scope were compared.", "pnpm: inputs=unchanged coverage=complete"},
		{commit, commit, "true", 0, "Version changes on matched paths:", "pnpm: inputs=unchanged coverage=complete"},
		{commit, missing, "false", 0, "No dependency paths could be compared.", "pnpm: inputs=changed coverage=unavailable"},
		{empty, empty, "false", 0, "No applicable pnpm input pairs", "pnpm: inputs=none coverage=none"},
		{base, partial, "false", 0, "Some dependency paths could not be compared.", "pnpm: inputs=changed coverage=partial"},
		{base, unknown, "false", 0, "Could not determine", "pnpm: inputs=indeterminate coverage=unavailable"},
		{commit, "invalid", "false", 1, "**Comparison failed.**", "pnpm: comparison command failed (exit 1)."},
	} {
		summary := filepath.Join(t.TempDir(), "summary")
		cmd := run(tc.base, tc.head, tc.counts, summary)
		log, err := cmd.CombinedOutput()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.code {
			t.Fatalf("head %q: expected exit %d, got %v: %s", tc.head, tc.code, err, log)
		}
		body, err := os.ReadFile(summary)
		if string(log) != tc.log+"\n" || strings.Contains(string(body), "pnpm: inputs=") {
			t.Errorf("expected log %q, got %q, summary %q", tc.log, log, body)
		}
		if err != nil || !strings.Contains(string(body), tc.want) || strings.Contains(string(body)+string(log), "private-root") {
			t.Fatalf("head %q: unexpected summary %q, error %v", tc.head, body, err)
		}
	}

	// A directory cannot accept a summary. The comparison result still reaches the log.
	log, err := run(base, partial, "false", t.TempDir()).CombinedOutput()
	if err != nil || string(log) != "pnpm: inputs=changed coverage=partial\nSummary unavailable.\n" {
		t.Fatalf("summary write failure: log %q, error %v", log, err)
	}
}

func TestActionResearchWorkflow(t *testing.T) {
	data, err := os.ReadFile("../../../.github/workflows/test.yml")
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		Jobs map[string]struct {
			Steps []struct {
				ID       string `yaml:"id"`
				If, Run  string
				Optional bool `yaml:"continue-on-error"`
				Env      map[string]string
			}
		}
	}
	if err := yaml.Unmarshal(data, &workflow); err != nil {
		t.Fatal(err)
	}
	steps := workflow.Jobs["vee-pnpm-research"].Steps
	if len(steps) < 5 {
		t.Fatal("missing regression checks or summary")
	}
	writer := steps[len(steps)-1]
	if writer.If != "always()" || !writer.Optional {
		t.Fatal("the summary must run after failures without gating the job")
	}
	for i, target := range []string{"graph-test", "trial-test", "summary-unit-test", "test-action"} {
		step := steps[len(steps)-5+i]
		key := []string{"GRAPH", "POLICY", "SUMMARY", "ACTION"}[i]
		if step.Optional || !strings.HasSuffix(step.Run, " "+target) || step.ID == "" ||
			writer.Env[key] != "${{ steps."+step.ID+".outcome }}" {
			t.Fatalf("missing outcome for %s", target)
		}
	}
	t.Run("writer_success", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "summary")
		args := filepath.Join(dir, "args")
		if err := os.WriteFile(path, []byte("existing\n"), 0600); err != nil {
			t.Fatal(err)
		}
		const mise = `#!/bin/sh
set -eu
while [ "$1" != "./internal/adapter/github/cmd/summary" ]; do shift; done
shift
printf '%s\n' "$@" > "$ARGS"
printf 'writer output\n' >> "$GITHUB_STEP_SUMMARY"
`
		if err := os.WriteFile(filepath.Join(dir, "mise"), []byte(mise), 0700); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("bash", "-eo", "pipefail", "-c", writer.Run)
		// Distinct synthetic outcomes expose reordered arguments.
		cmd.Env = []string{"HOME=" + dir, "PATH=" + dir, "ARGS=" + args, "GITHUB_STEP_SUMMARY=" + path,
			"GRAPH=success", "POLICY=failure", "SUMMARY=skipped", "ACTION=cancelled"}
		if out, err := cmd.CombinedOutput(); err != nil || len(out) != 0 {
			t.Fatalf("writer: %v, output %q", err, out)
		}
		if got, err := os.ReadFile(args); err != nil || string(got) != "research\nsuccess\nfailure\nskipped\ncancelled\n" {
			t.Fatalf("writer arguments %q, error %v", got, err)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != "existing\nwriter output\n" {
			t.Fatalf("summary %q, error %v", got, err)
		}
	})
	for _, name := range []string{"missing_mise", "writer_failure", "unwritable_summary"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if name != "missing_mise" {
				if err := os.WriteFile(filepath.Join(dir, "mise"), []byte("#!/bin/sh\necho private >&2\nexit 42\n"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			path := filepath.Join(dir, "summary")
			if name == "unwritable_summary" {
				path = dir
			} else if err := os.WriteFile(path, []byte("existing\n"), 0600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("bash", "-eo", "pipefail", "-c", writer.Run)
			cmd.Env = []string{"HOME=" + dir, "PATH=" + dir, "GITHUB_STEP_SUMMARY=" + path}
			if out, err := cmd.CombinedOutput(); err != nil || string(out) != "Summary unavailable.\n" {
				t.Fatalf("writer failure: %v, output %q", err, out)
			}
			if name != "unwritable_summary" {
				got, err := os.ReadFile(path)
				const want = "existing\n\n### pnpm research · Regression tests\n\nSummary unavailable. Check the setup and test steps in the vee-pnpm-research log.\n"
				if err != nil || string(got) != want {
					t.Fatalf("fallback summary %q, error %v", got, err)
				}
			}
		})
	}
}
