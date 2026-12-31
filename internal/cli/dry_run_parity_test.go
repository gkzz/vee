package cli

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestDryRunPlanMatchesEnabledChecks(t *testing.T) {
	initTestRepository(t)
	if err := os.MkdirAll(".github/workflows", 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, ".veerc.json", []byte(customManagerSettings(
		customManagerEntryForFile(false, "runtime", "Dockerfile", "FROM nginx:v(?P<version>[0-9]+)"),
	)))
	writeFile(t, "go.mod", []byte("module example.org/app\n\ngo 1.26\n\nrequire example.org/lib v1.0.0\n"))
	writeFile(t, "package.json", []byte(`{"dependencies":{"pkg":"1.0.0"}}`))
	writeFile(t, "mise.toml", []byte("min_version = '2026.1.0'\n[tools]\nnode = '22.1.0'\n[tasks.build.tools]\ngo = '1.1.0'\n"))
	writeFile(t, ".github/workflows/ci.yml", []byte("jobs:\n  test:\n    steps:\n      - uses: actions/checkout@v4\n"))
	writeFile(t, "Dockerfile", []byte("FROM nginx:v1\n"))
	testGit(t, "add", ".")
	commitRevision(t, "baseline")

	writeFile(t, "go.mod", []byte("module example.org/app\n\ngo 1.26\n\nrequire example.org/lib v1.1.0\n"))
	writeFile(t, "package.json", []byte(`{"dependencies":{"pkg":"2.0.0"}}`))
	writeFile(t, "mise.toml", []byte("min_version = '2026.2.0'\n[tools]\nnode = '22.2.0'\n[tasks.build.tools]\ngo = '1.2.0'\n"))
	writeFile(t, ".github/workflows/ci.yml", []byte("jobs:\n  test:\n    steps:\n      - uses: actions/checkout@v5\n"))
	writeFile(t, "Dockerfile", []byte("FROM nginx:v2\n"))
	testGit(t, "add", ".")

	wantPlan := "\".github/workflows/ci.yml\": github-actions.step\n" +
		"\"Dockerfile\": custom \"runtime\"\n" +
		"\"Dockerfile\": dockerfile.base-image\n" +
		"\"go.mod\": gomod.requirements\n" +
		"\"mise.toml\": mise.tools\n" +
		"\"mise.toml\": mise.minimum\n" +
		"\"mise.toml\": mise.task-tools\n" +
		"\"package.json\": npm.dependencies\n"
	wantResults := []string{
		"22.1.0", "22.2.0",
		"example.org/lib",
		"pkg",
		"nginx:v1",
		"nginx:v2",
		"checkout",
		"v4",
		"v5",
		"2026.1.0",
		"2026.2.0",
		"task \"build\" tool \"go\"",
		"runtime",
	}

	for _, tc := range []struct {
		name, target string
		revision     bool
	}{
		{name: "staged", target: "--staged"},
		{name: "revision", target: "BASE...HEAD", revision: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := tc.target
			if tc.revision {
				commitRevision(t, "updates")
				target = strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD~1"))) + "...HEAD"
			}
			checkRevisionDiff(t, []string{"diff", target, "--dry-run"}, 0, `"go.mod": gomod.requirements
"mise.toml": mise.tools
"package.json": npm.dependencies
`, "")
			flags := []string{target, "--config", "--mise-min-version", "--mise-task-tools", "--github-actions", "--dockerfile"}
			var plan, planErr bytes.Buffer
			if code := Run(t.Context(), append([]string{"diff"}, append(flags, "--dry-run")...), &plan, &planErr); code != 0 || planErr.Len() != 0 {
				t.Fatalf("dry-run: exit %d, stdout %q, stderr %q", code, plan.String(), planErr.String())
			}
			if plan.String() != wantPlan {
				t.Fatalf("dry-run plan mismatch\n got: %q\nwant: %q", plan.String(), wantPlan)
			}
			var result, resultErr bytes.Buffer
			if code := Run(t.Context(), append([]string{"diff"}, flags...), &result, &resultErr); code != 0 || resultErr.Len() != 0 {
				t.Fatalf("comparison: exit %d, stdout %q, stderr %q", code, result.String(), resultErr.String())
			}
			for _, want := range wantResults {
				if !strings.Contains(result.String(), want) {
					t.Errorf("normal comparison omitted %q: %s", want, result.String())
				}
			}
		})
	}
}

func TestDryRunLockPlanMatchesChangedLock(t *testing.T) {
	initTestRepository(t)
	writeFile(t, ".veerc.json", []byte(`{"managers":{"mise":{"lockfile":{"enabled":true}}}}`))
	writeFile(t, "mise.toml", []byte("[tools]\nnode = '22'\n"))
	lock := func(version string) string {
		return "lockfile_version=4\n[[tools.node]]\nbackend='core:node'\nversion='" + version + "'\nspecifiers=['22']\n"
	}
	writeFile(t, "mise.lock", []byte(lock("22.14.0")))
	testGit(t, "add", ".")
	commitRevision(t, "baseline lock")
	writeFile(t, "mise.lock", []byte(lock("22.15.0")))
	testGit(t, "add", "mise.lock")

	for _, tc := range []struct {
		name, target string
		revision     bool
	}{
		{name: "staged", target: "--staged"},
		{name: "revision", revision: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := tc.target
			if tc.revision {
				commitRevision(t, "lock update")
				target = strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD~1"))) + "...HEAD"
			}
			args := []string{"diff", target, "--config"}
			var plan, diag bytes.Buffer
			if code := Run(t.Context(), append([]string{"diff"}, append(args[1:], "--dry-run")...), &plan, &diag); code != 0 || diag.Len() != 0 {
				t.Fatalf("dry-run exit %d: %s", code, diag.String())
			}
			want := "\"mise.toml\": mise.tools\n\"mise.lock\": mise.lockfile\n\"mise.toml\": mise.lockfile\n"
			if plan.String() != want {
				t.Fatalf("plan %q, want %q", plan.String(), want)
			}
			var result, resultErr bytes.Buffer
			if code := Run(t.Context(), append([]string{"diff"}, args[1:]...), &result, &resultErr); code != 0 || resultErr.Len() != 0 {
				t.Fatalf("comparison exit %d: %s\n%s", code, result.String(), resultErr.String())
			}
			for _, text := range []string{"22.14.0", "22.15.0", "mise.lock"} {
				if !strings.Contains(result.String(), text) {
					t.Errorf("comparison omitted %q: %s", text, result.String())
				}
			}
		})
	}
}
