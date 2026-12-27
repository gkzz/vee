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
