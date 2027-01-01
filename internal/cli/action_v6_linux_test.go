package cli

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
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
		name, extra string
		exit        int
	}{
		{"complete", "", 0},
		{"incomplete", "      - uses: ${{ inputs.PRIVATE }}\n", 1},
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
			stage("22.15.0", "v2", "22", tc.extra)
			var direct, diagnostics bytes.Buffer
			args := []string{"--staged", "--config-path", ".veerc.json", "--mise-lock-expanded"}
			if code := runDiffWithFormat(t.Context(), args, &direct, &diagnostics, true); code != tc.exit {
				t.Fatalf("staged exit %d: %s", code, diagnostics.String())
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
				t.Fatalf("runner %+v: %v, stderr %s", result, err, stderr.String())
			}
			if replay.String() != direct.String() || stderr.String() != diagnostics.String() || !strings.Contains(log.String(), replay.String()) {
				t.Fatalf("runner differed from staged comparison: %s %s; want %s %s", log.String(), stderr.String(), direct.String(), diagnostics.String())
			}
			data, err := os.ReadFile(result.ReportPath)
			if err != nil {
				t.Fatal(err)
			}
			saved, err := report.ReadV6(data)
			if err != nil {
				t.Fatal(err)
			}
			failed := result.DiffStatus != 0 || result.ShowStatus != 0
			guidance := github.ReviewLog(&saved, failed, "")
			summary, err := github.DependencySummary(&replay, failed, &saved, "")
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{
				`job "lint" action "org/check"  v1 → v2`,
				`stage "build" image "node"  node:20 → node:22`,
				"22.14.0 → 22.15.0",
			} {
				if !strings.Contains(summary, want) || !strings.Contains(log.String(), want) {
					t.Fatalf("missing %q in log or summary: %s %s", want, log.String(), summary)
				}
			}
			if tc.exit == 0 {
				const totals = "1 tool update, 2 changed requirements"
				if !strings.Contains(summary, totals) || !strings.Contains(log.String(), totals) || stderr.Len() != 0 || guidance != "" {
					t.Fatalf("unexpected complete review: %s %s %s", summary, stderr.String(), guidance)
				}
				return
			}
			if !strings.Contains(guidance, "Comparison or replay needs attention") || !strings.Contains(stderr.String(), ".github/workflows/ci.yml:") {
				t.Fatalf("missing workflow diagnostic or guidance: %s %s", stderr.String(), guidance)
			}
			for _, output := range []string{log.String(), summary} {
				if !strings.Contains(output, "Comparison incomplete") || strings.Contains(output, "changed requirement") || strings.Contains(output, "tool update") {
					t.Fatalf("unexpected incomplete review: %s", output)
				}
			}
		})
	}
}
