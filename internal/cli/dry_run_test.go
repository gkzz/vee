package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestDryRunBaseline(t *testing.T) {
	initTestRepository(t)
	writeFile(t, ".veerc.json", []byte(customManagerSettings(customManagerEntryForFile(false, "first", "Dockerfile", "v(?P<version>[0-9]+)"), customManagerEntryForFile(true, "second", "Dockerfile", "v(?P<version>[0-9]+)"))))
	writeFile(t, "Dockerfile", []byte("FROM nginx:v1\n"))
	testGit(t, "add", ".")
	commitRevision(t, "base")
	testGit(t, "branch", "base")
	writeFile(t, "Dockerfile", []byte("FROM nginx:v2\n"))
	writeFile(t, ".veerc.json", []byte("{}"))
	testGit(t, "add", ".")
	writeFile(t, ".veerc.json", []byte("invalid"))
	for _, target := range []string{"--staged", "base...HEAD"} {
		if target != "--staged" {
			commitRevision(t, "update")
		}
		for _, dry := range []bool{true, false} {
			args := []string{"diff", target, "--dockerfile", "--config"}
			if dry {
				args = append(args, "--dry-run")
			}
			var out, diag bytes.Buffer
			if code := Run(t.Context(), args, &out, &diag); code != 0 || diag.Len() != 0 {
				t.Fatalf("%v: %d %s", args, code, diag.String())
			}
			for _, name := range []string{"Dockerfile", "first", "second"} {
				if !strings.Contains(out.String(), name) {
					t.Fatalf("%v: %s", args, out.String())
				}
			}
			if dry && (!strings.Contains(out.String(), "dockerfile.base-image") || strings.Contains(out.String(), "nginx")) {
				t.Fatal(out.String())
			}
		}
	}
}

func TestDryRunSkipsParsing(t *testing.T) {
	initTestRepository(t)
	writeFile(t, ".veerc.json", []byte("invalid"))
	testGit(t, "add", ".")
	commitRevision(t, "invalid settings")
	writeFile(t, "go.mod", []byte("invalid"))
	testGit(t, "add", ".")
	checkRevisionDiff(t, []string{"diff", "--staged", "--dry-run"}, 0, "\"go.mod\": gomod.requirements\n", "")
	for _, tc := range []struct {
		flag string
		code int
	}{{"--config", 1}, {"--json", 2}, {"--dry-run", 2}} {
		var out, diag bytes.Buffer
		if code := Run(t.Context(), []string{"diff", "--staged", "--dry-run", tc.flag}, &out, &diag); code != tc.code || out.Len() != 0 || diag.Len() == 0 {
			t.Fatalf("%s %d %s %s", tc.flag, code, out.String(), diag.String())
		}
	}
}

func TestDryRunLockOverride(t *testing.T) {
	initTestRepository(t)
	writeFile(t, ".veerc.json", []byte(`{"managers":{"mise":{"lockfile":{"enabled":true},"taskTools":{"enabled":true}}}}`))
	writeFile(t, "mise.toml", []byte("[tools]\n"))
	testGit(t, "add", ".")
	commitRevision(t, "settings")
	writeFile(t, "mise.lock", []byte("invalid"))
	testGit(t, "add", ".")
	checkRevisionDiff(t, []string{"diff", "--staged", "--dry-run"}, 0, "No checks planned\n", "")
	checkRevisionDiff(t, []string{"diff", "--config", "--staged", "--dry-run"}, 0, "\"mise.toml\": mise.tools\n\"mise.toml\": mise.task-tools\n\"mise.lock\": mise.lockfile\n\"mise.toml\": mise.lockfile\n", "")
	checkRevisionDiff(t, []string{"diff", "--config", "--staged", "--dry-run", "--mise-lock"}, 0, "\".config/mise/mise.lock\": mise.lockfile\n\".config/mise/config.toml\": mise.lockfile\n", "")
}
