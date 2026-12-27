//go:build !private

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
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
	for _, tc := range []struct {
		head string
		code int
		want string
	}{
		{commit, 0, "All reachable dependency paths in scope were compared."},
		{"invalid", 1, "**Comparison failed.**"},
	} {
		summary := filepath.Join(t.TempDir(), "summary")
		cmd := exec.Command("bash", "-eo", "pipefail", "-c", config.Runs.Steps[0].Run)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "GOPROXY=off", "GOSUMDB=off", "REPO=",
			"GITHUB_WORKSPACE="+repo, "GITHUB_ACTION_PATH="+action, "GITHUB_STEP_SUMMARY="+summary,
			"BASE="+commit, "HEAD_SHA="+tc.head, "SHOW_COUNTS=false")
		log, err := cmd.CombinedOutput()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.code {
			t.Fatalf("head %q: expected exit %d, got %v: %s", tc.head, tc.code, err, log)
		}
		body, err := os.ReadFile(summary)
		if err != nil || !strings.Contains(string(body), tc.want) || strings.Contains(string(body)+string(log), "private-root") {
			t.Fatalf("head %q: unexpected summary %q, error %v", tc.head, body, err)
		}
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
	steps := workflow.Jobs["pnpm-research"].Steps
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
				const want = "existing\n\n### pnpm research · Regression tests\n\nSummary unavailable. Check the setup and test steps in the pnpm-research log.\n"
				if err != nil || string(got) != want {
					t.Fatalf("fallback summary %q, error %v", got, err)
				}
			}
		})
	}
}
