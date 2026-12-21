package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestMiseLock(t *testing.T) {
	const dir = ".config/mise"
	const config = dir + "/config.toml"
	const lock = dir + "/mise.lock"
	entry := func(name, request, version string) string {
		return fmt.Sprintf("[[tools.%s]]\nbackend=%q\nspecifiers=[%q]\nversion=%q\n", name, "core:"+name, request, version)
	}
	node := entry("node", "22", "22.14.0")
	// Lock excerpts from https://github.com/gkzz/maestro-playground/pull/18.
	const oldMaestro = `[[tools.maestro]]
version = "cli-2.8.0"
backend = "github:mobile-dev-inc/maestro"
specifiers = ["cli-2.8.0"]

[tools.maestro."platforms.linux-arm64"]
checksum = "sha256:b3e561161904fb391875ca5834d5b22cf0b01c052dd1b408ad83e30d8f8951b3"
url = "https://github.com/mobile-dev-inc/Maestro/releases/download/cli-2.8.0/maestro.zip"
url_api = "https://api.github.com/repos/mobile-dev-inc/Maestro/releases/assets/496651875"
`
	const maestro = `[[tools.maestro]]
version = "cli-2.11.0"
backend = "github:mobile-dev-inc/maestro"
specifiers = ["cli-2.11.0"]

[tools.maestro."platforms.linux-arm64"]
checksum = "sha256:5384593cb4e7a106489e75a821d157dd43f4e438df6bc308b72e82c685e1283a"
checksum_source = "mise-versions"
url = "https://github.com/mobile-dev-inc/Maestro/releases/download/cli-2.11.0/maestro.zip"
url_api = "https://api.github.com/repos/mobile-dev-inc/Maestro/releases/assets/598310672"
`
	for _, tc := range []struct {
		name, tool, before, after, oldLock, newLock string
		status                                      string
		count, exit                                 int
	}{
		{"joint", "maestro", "cli-2.8.0", "cli-2.11.0", oldMaestro, maestro, "available", 1, 0},
		{"lock only", "node", "22", "22", entry("node", "22", "22.13.0"), node, "available", 1, 0},
		{"ambiguous", "node", "22", "22", entry("node", "22", "22.13.0"), node + entry("node", "22", "22.15.0"), "incomplete", 0, 1},
		{"unrelated", "maestro", "cli-2.8.0", "cli-2.11.0", oldMaestro, maestro + node, "available", 1, 0},
		{"unchanged versions", "node", "22", "22", node, node + maestro, "available", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			initTestRepository(t)
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			stage := func(request, entries string) {
				t.Helper()
				writeFile(t, config, []byte(fmt.Sprintf("tools.%s={version=%q, minimum_release_age='14d'}", tc.tool, request)))
				writeFile(t, lock, []byte("lockfile_version=1\n"+entries))
				testGit(t, "add", dir)
			}
			stage(tc.before, tc.oldLock)
			commitRevision(t, "before")
			base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
			stage(tc.after, tc.newLock)
			writeFile(t, lock, []byte("invalid working tree data"))
			check := func(target string) {
				t.Helper()
				run := func(exit int, args ...string) (string, string) {
					t.Helper()
					var out, diag bytes.Buffer
					if code := Run(t.Context(), args, &out, &diag); code != exit {
						t.Fatalf("%v: exit %d stdout %s stderr %s", args, code, out.String(), diag.String())
					}
					return out.String(), diag.String()
				}
				plain, stderr := run(0, "diff", target, "--json")
				if stderr != "" || !strings.Contains(plain, `"schemaVersion":1`) || strings.Contains(plain, "miseLock") || (tc.before == tc.after && !strings.Contains(plain, `"changes":[]`)) {
					t.Fatal(plain, stderr)
				}
				text, diag := run(tc.exit, "diff", "--mise-lock", target)
				data, stderr := run(tc.exit, "diff", target, "--json", "--mise-lock")
				var got struct {
					SchemaVersion int
					Complete      bool
					Changes       []json.RawMessage
					MiseLock      struct {
						Path, Status string
						Updates      []struct{ Name, RequestedBefore, RequestedAfter, LockedBefore, LockedAfter string }
					}
				}
				if err := json.Unmarshal([]byte(data), &got); err != nil || stderr != "" || got.SchemaVersion != 2 || got.Complete != (tc.exit == 0) || len(got.Changes) != 0 || got.MiseLock.Path != lock || got.MiseLock.Status != tc.status || len(got.MiseLock.Updates) != tc.count {
					t.Fatal(data, stderr, err)
				}
				if tc.count == 1 {
					u := got.MiseLock.Updates[0]
					if tc.tool == "maestro" && (u.LockedBefore != tc.before || u.LockedAfter != tc.after) {
						t.Fatal(data)
					}
					if u.Name != tc.tool || u.RequestedBefore != tc.before || u.RequestedAfter != tc.after || u.LockedBefore == u.LockedAfter || !strings.Contains(text, "1 tool update") || !strings.Contains(text, "requested") || !strings.Contains(text, "locked") {
						t.Fatal(data, text)
					}
				}
				if tc.exit == 1 && (diag == "" || !strings.Contains(text, "Comparison incomplete") || strings.Contains(text, "tool update")) {
					t.Fatal(text, diag)
				}
				t.Run("offline "+target, func(t *testing.T) {
					t.Chdir(t.TempDir())
					t.Setenv("PATH", t.TempDir())
					writeFile(t, "saved.json", []byte(data))
					for _, source := range []string{"saved.json", "-"} {
						var stdin strings.Reader
						if source == "-" {
							stdin.Reset(data)
						}
						var out, errOut bytes.Buffer
						if code := runShow([]string{source}, &stdin, &out, &errOut); code != tc.exit || out.String() != text || errOut.String() != diag {
							t.Fatal(code, out.String(), errOut.String())
						}
					}
				})
			}
			check("--staged")
			commitRevision(t, "after")
			check(base + "...HEAD")
		})
	}
}

func TestMiseLockRevalidation(t *testing.T) {
	testAddedRepository(t)
	if err := os.MkdirAll(".config/mise", 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, ".config/mise/mise.lock", []byte("lockfile_version=1\n"))
	installGitWrapper(t, `for arg do
 if [ "$arg" = cat-file ]; then
   "$REAL_GIT" -c core.hooksPath=/dev/null add .config/mise/mise.lock || exit 1
 fi
done`)
	checkRevisionDiff(t, []string{"diff", "--staged", "--mise-lock"}, 1, "", "snapshot_changed_during_review")
}

func TestMiseLockMissingAndRequestOnly(t *testing.T) {
	initTestRepository(t)
	const config = ".config/mise/config.toml"
	const lock = ".config/mise/mise.lock"
	if err := os.MkdirAll(".config/mise", 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, config, []byte("tools.node='22'"))
	testGit(t, "add", config)
	commitRevision(t, "before")
	writeFile(t, config, []byte("tools.node='22.1'"))
	testGit(t, "add", config)
	args := []string{"diff", "--staged", "--mise-lock"}
	var out, diag bytes.Buffer
	if code := Run(t.Context(), args, &out, &diag); code != 0 || diag.Len() != 0 || !strings.Contains(out.String(), "Mise lock data unavailable") || !strings.Contains(out.String(), "1 changed requirement") {
		t.Fatal(code, out.String(), diag.String())
	}
	writeFile(t, lock, []byte("lockfile_version=1\n[[tools.node]]\nbackend='core:node'\nversion='22.1.0'\nspecifiers=['22','22.1']"))
	testGit(t, "add", lock)
	out.Reset()
	if code := Run(t.Context(), args, &out, &diag); code != 1 || !strings.Contains(out.String(), "22 → 22.1") || strings.Contains(out.String(), "changed requirement") || !strings.Contains(diag.String(), "lockfile missing") {
		t.Fatal(code, out.String(), diag.String())
	}
	testGit(t, "restore", "--staged", config)
	commitRevision(t, "add lock")
	testGit(t, "add", config)
	out.Reset()
	diag.Reset()
	if code := Run(t.Context(), args, &out, &diag); code != 0 || diag.Len() != 0 || !strings.Contains(out.String(), "22.1.0 (unchanged)") || !strings.Contains(out.String(), "1 tool update") {
		t.Fatal(code, out.String(), diag.String())
	}
}

func TestMiseLockUnavailableWithUnsupportedDeclaration(t *testing.T) {
	initTestRepository(t)
	const config = ".config/mise/config.toml"
	if err := os.MkdirAll(".config/mise", 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, config, []byte("tools.node='22'"))
	testGit(t, "add", config)
	commitRevision(t, "before")
	base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
	writeFile(t, config, []byte("tools.node=['22','23']"))
	testGit(t, "add", config)

	check := func(target string) {
		t.Helper()
		var out, diag bytes.Buffer
		args := []string{"diff", target, "--mise-lock", "--json"}
		if code := Run(t.Context(), args, &out, &diag); code != 1 || diag.Len() != 0 ||
			!strings.Contains(out.String(), `"complete":false`) ||
			!strings.Contains(out.String(), `"code":"unsupportedMiseDeclaration"`) ||
			!strings.Contains(out.String(), `"status":"unavailable"`) {
			t.Errorf("%s: exit %d stdout %s stderr %s", target, code, out.String(), diag.String())
		}
	}
	check("--staged")
	commitRevision(t, "after")
	check(base + "...HEAD")
}
