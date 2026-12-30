package cli

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestSharedConfigPath(t *testing.T) {
	initTestRepository(t)
	const path = ".config/vee/review settings.json"
	if err := os.MkdirAll(".config/vee", 0700); err != nil {
		t.Fatal(err)
	}
	run := func(want int, args ...string) string {
		t.Helper()
		var out, diag bytes.Buffer
		status := runDiff(t.Context(), args, &out, &diag)
		if status != want || (want == 0) != (diag.Len() == 0) || (want != 0 && out.Len() != 0) {
			t.Fatalf("%v: status %d, stdout %q, stderr %q", args, status, out.String(), diag.String())
		}
		return out.String()
	}
	run(1, "--config-path", path, "--staged")
	writeFile(t, path, []byte(`{"managers":{"mise":{"taskTools":{"enabled":true}}}}`))
	writeFile(t, ".veerc.json", []byte("invalid"))
	writeFile(t, "mise.toml", []byte("[tasks.build.tools]\nnode = '20'\n"))
	testGit(t, "add", ".")
	commitRevision(t, "base")
	base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
	writeFile(t, path, []byte("{}"))
	writeFile(t, "mise.toml", []byte("[tasks.build.tools]\nnode = '22'\n"))
	testGit(t, "add", ".")
	for _, target := range []string{"--staged", base + "...HEAD"} {
		if target != "--staged" {
			commitRevision(t, "target")
		}
		run(1, target, "--config-path", "missing")
		for _, flags := range [][]string{nil, {"--json"}} {
			got := run(0, append([]string{"--config-path", path, target}, flags...)...)
			want := run(0, append([]string{target, "--mise-task-tools"}, flags...)...)
			if got != want || !strings.Contains(got, "node") {
				t.Fatalf("%s: got %q, want %q", target, got, want)
			}
		}
	}
}

func TestConfiguredReferences(t *testing.T) {
	initTestRepository(t)
	writeFile(t, ".veerc.json", []byte(`{"managers":{"github-actions":{"step":{"enabled":true}},"dockerfile":{"baseImage":{"enabled":true}}}}`))
	writeFile(t, "Dockerfile", []byte("FROM node:20 AS build\n"))
	testGit(t, "add", ".")
	commitRevision(t, "base")
	for _, tc := range []struct {
		image string
		code  int
	}{
		{"FROM node:20 AS build\n", 0},
		{"FROM node:22 AS build\nFROM ${BASE} AS runtime\n", 1},
	} {
		writeFile(t, "Dockerfile", []byte(tc.image))
		testGit(t, "add", ".")
		for _, json := range []bool{false, true} {
			explicit := []string{"--staged", "--dockerfile", "--github-actions"}
			configured := []string{"--config-path", ".veerc.json", "--staged"}
			if json {
				explicit = append(explicit, "--json")
				configured = append(configured, "--json")
			}
			var want, wantErr, got, diag bytes.Buffer
			code := runDiffWithFormat(t.Context(), explicit, &want, &wantErr, json)
			status := runDiffWithFormat(t.Context(), configured, &got, &diag, json)
			if status != tc.code || code != status || got.String() != want.String() || diag.String() != wantErr.String() {
				t.Fatalf("%v: %d %q %q, want %d %q %q", configured, status, got.String(), diag.String(), code, want.String(), wantErr.String())
			}
			if tc.code == 1 && !strings.Contains(got.String(), "node:22") {
				t.Fatalf("lost confirmed change: %s", got.String())
			}
		}
		var out, diag bytes.Buffer
		if runDiff(t.Context(), []string{"--staged", "--config", "--json"}, &out, &diag) != 1 || out.Len() != 0 || !strings.Contains(diag.String(), "JSON v6") {
			t.Fatalf("legacy output: %q %q", out.String(), diag.String())
		}
	}
}
