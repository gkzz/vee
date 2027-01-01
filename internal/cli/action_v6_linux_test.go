package cli

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/actionrun"
	"github.com/gkzz/vee/internal/adapter/github"
	"github.com/gkzz/vee/internal/report"
)

// Run the candidate commands in child processes so actionrun sees real exit
// statuses and must pass the saved report from diff to show.
func TestV6ActionCommand(t *testing.T) {
	args := flag.Args()
	if len(args) < 2 || args[0] != "vee-v6" {
		t.Skip("subprocess only")
	}
	args = args[1:]
	switch args[0] {
	case "diff":
		os.Exit(runDiffWithFormat(t.Context(), args[1:], os.Stdout, os.Stderr, true))
	case "show":
		os.Exit(runShowWithReader(args[1:], os.Stdin, os.Stdout, os.Stderr, report.ReadV6))
	default:
		t.Fatalf("unexpected candidate command %q", args)
	}
}

func TestV6ActionReplay(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("VEE_TEST_BINARY", exe)
	bin := filepath.Join(t.TempDir(), "vee")
	const script = `#!/bin/sh
exec "$VEE_TEST_BINARY" -test.run '^TestV6ActionCommand$' -- vee-v6 "$@"
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, extra       string
		empty             bool
		exit, diagnostics int
	}{
		{name: "empty", empty: true},
		{name: "complete"},
		{name: "incomplete", extra: "      - uses: ${{ inputs.PRIVATE }}\n", exit: 1, diagnostics: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			initTestRepository(t)
			if err := os.MkdirAll(".github/workflows", 0700); err != nil {
				t.Fatal(err)
			}
			writeFile(t, ".veerc.json", []byte(`{"managers":{"github-actions":{"step":{"enabled":true}},"dockerfile":{"baseImage":{"enabled":true}}}}`))
			writeFile(t, "mise.toml", []byte("[tools]\nnode = '22'\n"))
			stage := func(version, ref, image, extra string) {
				writeFile(t, "mise.lock", []byte(fmt.Sprintf("lockfile_version=4\n[[tools.node]]\nbackend='core:node'\nversion='%s'\nspecifiers=['22']\n", version)))
				writeFile(t, ".github/workflows/ci.yml", []byte("jobs:\n  lint:\n    steps:\n      - uses: org/check@"+ref+"\n"+extra))
				writeFile(t, "Dockerfile", []byte("FROM node:"+image+" AS build\n"))
				testGit(t, "add", ".")
			}
			stage("22.14.0", "v1", "20", "")
			commitRevision(t, "base")
			if tc.empty {
				stage("22.14.0", "v1", "20", "# comment only\n")
				writeFile(t, "Dockerfile", []byte("FROM node:20 AS build\n# comment only\n"))
				testGit(t, "add", "Dockerfile")
			} else {
				stage("22.15.0", "v2", "22", tc.extra)
			}
			var direct, diagnostics bytes.Buffer
			args := []string{"--staged", "--config-path", ".veerc.json", "--mise-lock-expanded"}
			if code := runDiffWithFormat(t.Context(), args, &direct, &diagnostics, true); code != tc.exit {
				t.Fatalf("staged exit %d, want %d", code, tc.exit)
			}
			commitRevision(t, "update")
			var log, stderr, replay bytes.Buffer
			result, err := actionrun.Run(t.Context(), actionrun.Config{
				BaseSHA: strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD^"))),
				HeadSHA: strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD"))),
				VeePath: bin, ScratchDir: t.TempDir(), Replay: &replay,
				ConfigPath: ".veerc.json", MiseLockExpanded: true,
			}, &log, &stderr)
			if err != nil || result.DiffStatus != tc.exit || result.ShowStatus != tc.exit {
				t.Fatalf("runner diff=%d show=%d, want both %d (error %v)", result.DiffStatus, result.ShowStatus, tc.exit, err)
			}
			if replay.String() != direct.String() || stderr.String() != diagnostics.String() || !strings.Contains(log.String(), replay.String()) {
				t.Fatal("runner output differed from staged comparison")
			}
			data, err := os.ReadFile(result.ReportPath)
			if err != nil {
				t.Fatal(err)
			}
			saved, err := report.ReadV6(data)
			if err != nil {
				t.Fatal(err)
			}
			if want := tc.exit == 0; saved.Complete != want {
				t.Fatalf("report completeness = %t, want %t", saved.Complete, want)
			}
			if saved.Replay == nil || saved.Replay.LockMode != "expanded" {
				t.Fatal("expected saved replay scope with expanded lock mode")
			}
			wantEnabled := []string{
				"gomod.requirements", "npm.dependencies", "mise.tools",
				"mise.lockfile", "github-actions.step", "dockerfile.base-image",
			}
			gotEnabled := slices.Clone(saved.Replay.Enabled)
			slices.Sort(gotEnabled)
			slices.Sort(wantEnabled)
			if !slices.Equal(gotEnabled, wantEnabled) {
				t.Fatalf("enabled checks = %v, want %v", gotEnabled, wantEnabled)
			}
			failed := result.DiffStatus != 0 || result.ShowStatus != 0
			guidance := github.ReviewLog(&saved, failed, "")
			summary, err := github.DependencySummary(&replay, failed, &saved, "")
			if err != nil {
				t.Fatal(err)
			}
			for name, output := range map[string]string{
				"report": string(data), "log": log.String(), "stderr": stderr.String(),
				"summary": summary, "guidance": guidance,
			} {
				if strings.Contains(output, "PRIVATE") {
					t.Errorf("%s leaked workflow input", name)
				}
			}
			if tc.empty {
				if len(saved.Changes) != 0 || len(saved.Diagnostics) != 0 || stderr.Len() != 0 || !strings.Contains(log.String(), "No dependency changes.") {
					t.Fatal("expected a clean comparison without dependency changes")
				}
				for _, pair := range saved.MisePairs {
					if len(pair.Updates) != 0 {
						t.Fatal("unexpected grouped update")
					}
				}
				for _, want := range []string{"No changes detected", "GitHub Actions steps", "Dockerfile base images", "mise lockfiles"} {
					if !strings.Contains(guidance, want) || !strings.Contains(summary, want) {
						t.Errorf("missing %q in empty review guidance or summary", want)
					}
				}
				for _, avoid := range []string{
					"Comparison incomplete", "Comparison or replay needs attention",
					"No changes confirmed", "Unverified replay", "This comparison excludes mise lockfiles",
					"mise minimum version checks are enabled", "mise task tool checks are enabled",
				} {
					if strings.Contains(guidance, avoid) {
						t.Errorf("unexpected %q in empty review guidance", avoid)
					}
					if strings.Contains(summary, avoid) {
						t.Errorf("unexpected %q in empty review summary", avoid)
					}
				}
				return
			}
			if len(saved.Changes) != 2 || len(saved.Diagnostics) != tc.diagnostics {
				t.Fatalf("got %d changes and %d diagnostics, want 2 and %d", len(saved.Changes), len(saved.Diagnostics), tc.diagnostics)
			}
			if len(saved.MisePairs) != 1 || len(saved.MisePairs[0].Updates) != 1 {
				t.Fatal("expected one grouped mise lock update")
			}
			for _, want := range []string{
				`job "lint" action "org/check"  v1 → v2`,
				`stage "build" image "node"  node:20 → node:22`,
				"22.14.0 → 22.15.0",
			} {
				if !strings.Contains(summary, want) || !strings.Contains(log.String(), want) {
					t.Fatalf("missing %q in log or summary", want)
				}
			}
			if tc.exit == 0 {
				const totals = "1 tool update, 2 changed requirements"
				if !strings.Contains(summary, totals) || !strings.Contains(log.String(), totals) || stderr.Len() != 0 || guidance != "" {
					t.Fatal("unexpected complete review")
				}
				return
			}
			if !strings.Contains(guidance, "Comparison or replay needs attention") || !strings.Contains(stderr.String(), ".github/workflows/ci.yml:") {
				t.Fatal("missing workflow diagnostic or guidance")
			}
			for _, output := range []string{log.String(), summary} {
				if !strings.Contains(output, "Comparison incomplete") || strings.Contains(output, "changed requirement") || strings.Contains(output, "tool update") {
					t.Fatal("unexpected incomplete review")
				}
			}
		})
	}
}
