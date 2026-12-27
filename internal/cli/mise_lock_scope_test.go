package cli

import (
	"bytes"
	"os"
	"testing"

	"github.com/gkzz/vee/internal/report"
)

func TestSelectedMiseLockScope(t *testing.T) {
	const config = "[tools]\nnode = '22'\n"
	const lock = "lockfile_version=4\n[[tools.node]]\nbackend='core:node'\nspecifiers=['22']\nversion='22.13.0'\n"
	for _, tc := range []struct {
		name         string
		dir          string
		files        map[string]string
		withBaseLock bool
		status       string
		exit         int
	}{
		{"existing directory without pair", "docs", map[string]string{"docs/file": "present"}, false, "", 0},
		{"unselected lock", "docs", map[string]string{"docs/file": "present", "other/mise.lock": lock}, false, "", 0},
		{"missing both locks", "tools", map[string]string{"tools/mise.toml": config}, false, "unavailable", 0},
		{"deleted lock", "tools", map[string]string{"tools/mise.toml": config}, true, "incomplete", 1},
		{"fixed pair selected twice", ".config/mise", map[string]string{".config/mise/config.toml": config, ".config/mise/mise.lock": lock}, true, "available", 0},
		{"three competing owners", ".config/mise", map[string]string{".config/mise/config.toml": config, ".config/mise/.mise.toml": config, ".config/mise/mise.toml": config, ".config/mise/mise.lock": lock}, true, "incomplete", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			initTestRepository(t)
			before := map[string]string{"baseline": "present"}
			if tc.withBaseLock {
				for k, v := range tc.files {
					before[k] = v
				}
				before[tc.dir+"/mise.lock"] = lock
			}
			stageMiseDirectorySnapshot(t, nil, before)
			commitRevision(t, "base")
			if tc.withBaseLock && tc.dir == ".config/mise" {
				tc.files[tc.dir+"/mise.lock"] = lock + "# changed\n"
			}
			stageMiseDirectorySnapshot(t, before, tc.files)
			var out, diag bytes.Buffer
			args := []string{"diff", "--mise-lock-dir", tc.dir, "--staged", "--mise-lock-expanded", "--json"}
			if code := Run(t.Context(), args, &out, &diag); code != tc.exit {
				t.Fatalf("exit %d: %s%s", code, out.String(), diag.String())
			}
			got, err := report.ReadJSON(out.Bytes())
			if err != nil {
				t.Fatalf("invalid report: %v: %s", err, out.String())
			}
			if tc.status == "" {
				if len(got.MisePairs) != 0 {
					t.Fatalf("unexpected pair: %s", out.String())
				}
			} else if len(got.MisePairs) != 1 || got.MisePairs[0].Status != tc.status {
				t.Fatalf("expected one %s pair: %s", tc.status, out.String())
			}
		})
	}
}

func TestSelectedMiseDirectoryRevalidation(t *testing.T) {
	for _, file := range []string{"readme", "mise.lock"} {
		t.Run(file, func(t *testing.T) {
			testAddedRepository(t)
			if err := os.Mkdir("env", 0700); err != nil {
				t.Fatal(err)
			}
			writeFile(t, "env/"+file, []byte("lockfile_version=1\n"))
			installGitWrapper(t, `for arg do
 if [ "$arg" = cat-file ]; then
   "$REAL_GIT" -c core.hooksPath=/dev/null add env || exit 1
 fi
done`)
			checkRevisionDiff(t, []string{"diff", "--staged", "--mise-lock-expanded", "--mise-lock-dir", "env"}, 1, "", "snapshot_changed_during_review")
		})
	}
}

func TestSelectedMiseSymlink(t *testing.T) {
	initTestRepository(t)
	if err := os.Mkdir("real", 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, "real/mise.toml", []byte("[tools]\nnode='22'\n"))
	if err := os.Symlink("real", "alias"); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	testGit(t, "add", "real", "alias")
	commitRevision(t, "baseline")
	var out, diag bytes.Buffer
	if code := Run(t.Context(), []string{"diff", "--staged", "--mise-lock-expanded", "--mise-lock-dir", "alias", "--json"}, &out, &diag); code != 1 {
		t.Fatalf("exit %d: %s%s", code, out.String(), diag.String())
	}
	r, err := report.ReadJSON(out.Bytes())
	if err != nil || r.Complete || len(r.MisePairs) != 0 || len(r.Diagnostics) != 1 || r.Diagnostics[0].PackageFile != "alias" {
		t.Fatalf("unexpected result: %s (%v)", out.String(), err)
	}
}
