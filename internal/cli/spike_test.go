package cli

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestLockfileSpike(t *testing.T) {
	initTestRepository(t)
	if err := os.MkdirAll(".github/workflows", 0700); err != nil {
		t.Fatal(err)
	}
	testGit(t, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "base")
	base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
	writeFile(t, "mise.toml", []byte("min_version = '2026.12.1'\n"))
	writeFile(t, "mise.lock", []byte("[[tools.go]]\nversion = '1.26.0'\n"))
	writeFile(t, "pnpm-lock.yaml", []byte("lockfileVersion: '9.0'\nimporters: {}\npackages:\n  lib@1.2.3: {}\n"))
	writeFile(t, ".github/workflows/actions.lock", []byte(`version: 'v0.0.3'
workflows:
  test.yml: ['actions/checkout@v7']
dependencies:
  actions/checkout@v7:
    ref: v7
    commit: sha1-0123456789012345678901234567890123456789
`))
	testGit(t, "add", ".")
	run := func(args ...string) string {
		t.Helper()
		var out, diag bytes.Buffer
		if code := Run(t.Context(), args, &out, &diag); code != 0 || diag.Len() != 0 {
			t.Fatalf("%v: %d %s", args, code, diag.String())
		}
		return out.String()
	}
	t.Setenv("VEE_SPIKE_LOCKFILES", "")
	if got := run("diff", "--staged"); got != "No dependency changes.\n" {
		t.Fatal(got)
	}
	t.Setenv("VEE_SPIKE_LOCKFILES", "1")
	want := run("diff", "--staged")
	for _, fragment := range []string{"2026.12.1", "1.26.0", "lib", "actions/checkout"} {
		if !strings.Contains(want, fragment) {
			t.Errorf("missing %q in %s", fragment, want)
		}
	}
	commitRevision(t, "update")
	saved := run("diff", base+"...HEAD", "--json")
	writeFile(t, "report.json", []byte(saved))
	if got := run("show", "report.json"); got != want {
		t.Fatalf("got %s want %s", got, want)
	}

	t.Setenv("VEE_SPIKE_LOCKFILES", "")
	var out, diag bytes.Buffer
	if code := Run(t.Context(), []string{"show", "report.json"}, &out, &diag); code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), "schema version") {
		t.Fatalf("normal reader accepted spike report: %d %q %q", code, out.String(), diag.String())
	}
}

func TestRuntimeSpike(t *testing.T) {
	initTestRepository(t)
	if err := os.MkdirAll(".github/workflows", 0700); err != nil {
		t.Fatal(err)
	}
	testGit(t, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "base")
	writeFile(t, "go.mod", []byte("module example.org/foo\ngo 1.25.0\ntoolchain go1.26.1\n"))
	writeFile(t, "package.json", []byte(`{"packageManager":"pnpm@9.15.0","engines":{"node":">=20"}}`))
	writeFile(t, ".github/workflows/test.yml", []byte("jobs:\n  build:\n    steps:\n      - uses: actions/cache@v6\n"))
	testGit(t, "add", ".")
	t.Setenv("VEE_SPIKE_LOCKFILES", "")
	t.Setenv("VEE_SPIKE_RUNTIMES", "1")
	var saved, out, diag bytes.Buffer
	if c := Run(t.Context(), []string{"diff", "--staged", "--json"}, &saved, &diag); c != 0 {
		t.Fatal(diag.String())
	}
	if c := runShow([]string{"-"}, &saved, &out, &diag); c != 0 {
		t.Fatal(diag.String())
	}
	for _, v := range []string{"1.25.0", "go1.26.1", "pnpm@9.15.0", "engines.node", "actions/cache"} {
		if !strings.Contains(out.String(), v) {
			t.Errorf("missing %q in %q", v, out.String())
		}
	}
}
