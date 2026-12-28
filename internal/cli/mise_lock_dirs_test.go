package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/report"
)

func TestMiseLockDirectories(t *testing.T) {
	lock := func(version string) string {
		return fmt.Sprintf("lockfile_version=4\n[[tools.node]]\nbackend='core:node'\nspecifiers=['22']\nversion=%q\n", version)
	}
	config := "[tools]\nnode = '22'\n"
	flutter := func(version string) map[string]string {
		return map[string]string{
			".config/flutter/mise.toml": fmt.Sprintf("[tools]\nflutter = %q\n", version),
			".config/flutter/mise.lock": fmt.Sprintf("lockfile_version=1\n[[tools.flutter]]\nbackend='http:flutter'\nspecifiers=[%q]\nversion=%q\n", version, version),
		}
	}
	// Minimal declarations from gkzz/maestro-playground#91. The selected
	// Flutter environment is unchanged while the fixed Maestro lock moves.
	maestro := func(version string) map[string]string {
		files := flutter("3.50.1")
		files[".config/mise/config.toml"] = "tools.maestro='latest'\n"
		files[".config/mise/mise.lock"] = fmt.Sprintf(`lockfile_version=1
[[tools.maestro]]
version=%q
backend="github:mobile-dev-inc/maestro"
specifiers=["latest"]
`, version)
		return files
	}
	cases := []struct {
		name           string
		dirs           []string
		before, after  map[string]string
		complete       bool
		wantDirs       []string
		wantPairs      []string
		wantUpdates    []string
		wantDiagnostic bool
		jointTool      string
		fixedLockOnly  bool
	}{
		{
			name: "Flutter request and lock change together",
			dirs: []string{".config/flutter"}, before: flutter("3.50.0"), after: flutter("3.50.1"),
			complete: true, wantPairs: []string{".config/flutter/mise.lock"},
			wantUpdates: []string{"3.50.0", "3.50.1"}, jointTool: "flutter",
		},
		{
			name: "unchanged Flutter selection with a fixed Maestro lock-only update",
			dirs: []string{".config/flutter"}, before: maestro("cli-2.13.0"), after: maestro("cli-2.14.0"),
			complete: true, wantPairs: []string{".config/mise/mise.lock"},
			wantUpdates: []string{"cli-2.13.0", "cli-2.14.0"}, fixedLockOnly: true,
		},
		{
			name: "selected nested lock-only update",
			dirs: []string{".config/flutter"},
			before: map[string]string{
				".config/flutter/mise.toml": config,
				".config/flutter/mise.lock": lock("22.13.0"),
			},
			after: map[string]string{
				".config/flutter/mise.toml": config,
				".config/flutter/mise.lock": lock("22.14.0"),
			},
			complete: true, wantPairs: []string{".config/flutter/mise.lock"}, wantUpdates: []string{"22.13.0", "22.14.0"},
		},
		{
			name: "root and selected nested pairs remain separate",
			dirs: []string{"apps/node"},
			before: map[string]string{
				"mise.toml":           config,
				"mise.lock":           lock("22.13.0"),
				"apps/node/mise.toml": config,
				"apps/node/mise.lock": lock("22.14.0"),
			},
			after: map[string]string{
				"mise.toml":           config,
				"mise.lock":           lock("22.14.0"),
				"apps/node/mise.toml": config,
				"apps/node/mise.lock": lock("22.15.0"),
			},
			complete: true, wantPairs: []string{"apps/node/mise.lock", "mise.lock"},
			wantUpdates: []string{"22.14.0", "22.15.0", "22.13.0", "22.14.0"},
		},
		{
			name: "nested format 1 lock update",
			dirs: []string{"apps/go"},
			before: map[string]string{
				"apps/go/mise.toml": config,
				"apps/go/mise.lock": strings.Replace(lock("1.26.0"), "lockfile_version=4", "lockfile_version=1", 1),
			},
			after: map[string]string{
				"apps/go/mise.toml": config,
				"apps/go/mise.lock": strings.Replace(lock("1.26.1"), "lockfile_version=4", "lockfile_version=1", 1),
			},
			complete: true, wantPairs: []string{"apps/go/mise.lock"}, wantUpdates: []string{"1.26.0", "1.26.1"},
		},
		{
			name: "valid pair is retained when another selection is missing",
			dirs: []string{"apps/good", "apps/missing"},
			before: map[string]string{
				"apps/good/mise.toml": config,
				"apps/good/mise.lock": lock("22.13.0"),
			},
			after: map[string]string{
				"apps/good/mise.toml": config,
				"apps/good/mise.lock": lock("22.14.0"),
			},
			complete: false, wantPairs: []string{"apps/good/mise.lock"},
			wantUpdates: []string{"22.13.0", "22.14.0"}, wantDiagnostic: true,
		},
		{
			name: "configuration move is incomplete",
			dirs: []string{"apps/node"},
			before: map[string]string{
				"apps/node/mise.toml": config,
				"apps/node/mise.lock": lock("22.13.0"),
			},
			after: map[string]string{
				"apps/node/.mise.toml": config,
				"apps/node/mise.lock":  lock("22.14.0"),
			},
			complete: false, wantPairs: []string{"apps/node/mise.lock"}, wantDiagnostic: true,
		},
		{
			name: "ambiguous adjacent configurations are incomplete",
			dirs: []string{"apps/node"},
			before: map[string]string{
				"apps/node/mise.toml": config,
				"apps/node/mise.lock": lock("22.13.0"),
			},
			after: map[string]string{
				"apps/node/mise.toml":  config,
				"apps/node/.mise.toml": config,
				"apps/node/mise.lock":  lock("22.14.0"),
			},
			complete: false, wantPairs: []string{"apps/node/mise.lock"}, wantDiagnostic: true,
		},
		{
			name:     "explicit directories missing from both snapshots are sorted in scope",
			dirs:     []string{"z-app", "a-app"},
			complete: false, wantDirs: []string{"a-app", "z-app"}, wantDiagnostic: true,
		},
		{
			name: "unchanged selected directory still appears in empty report",
			dirs: []string{"apps/node"},
			before: map[string]string{
				"apps/node/mise.toml": config,
				"apps/node/mise.lock": lock("22.14.0"),
			},
			after: map[string]string{
				"apps/node/mise.toml": config,
				"apps/node/mise.lock": lock("22.14.0"),
			},
			complete: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			initTestRepository(t)
			stageMiseDirectorySnapshot(t, nil, tc.before)
			testGit(t, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "before")
			base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
			stageMiseDirectorySnapshot(t, tc.before, tc.after)

			check := func(target string, reverse bool) {
				t.Helper()
				args := append([]string{"diff", target, "--mise-lock-expanded"}, miseDirectoryArgs(tc.dirs)...)
				var plain, diag bytes.Buffer
				wantExit := 0
				if !tc.complete {
					wantExit = 1
				}
				if code := Run(t.Context(), args, &plain, &diag); code != wantExit {
					t.Fatalf("%v: exit %d, want %d, stdout %q, stderr %q", args, code, wantExit, plain.String(), diag.String())
				}
				wantDirs := tc.wantDirs
				if wantDirs == nil {
					wantDirs = slices.Clone(tc.dirs)
					slices.Sort(wantDirs)
				}
				quotedDirs := make([]string, len(wantDirs))
				for i, dir := range wantDirs {
					quotedDirs[i] = strconv.Quote(dir)
				}
				if !strings.Contains(plain.String(), "Selected mise lock directories: "+strings.Join(quotedDirs, ", ")) {
					t.Fatalf("selected scope missing from text: %q", plain.String())
				}

				jsonArgs := append([]string{"diff", target, "--mise-lock-expanded", "--json"}, miseDirectoryArgs(tc.dirs)...)
				var encoded, jsonDiag bytes.Buffer
				if code := Run(t.Context(), jsonArgs, &encoded, &jsonDiag); code != wantExit {
					t.Fatalf("%v: exit %d, want %d, stdout %q, stderr %q", jsonArgs, code, wantExit, encoded.String(), jsonDiag.String())
				}
				got, err := report.ReadJSON(encoded.Bytes())
				if err != nil || got.SchemaVersion != 4 || got.Complete != tc.complete ||
					!slices.Equal(got.MiseLockDirs, wantDirs) || jsonDiag.Len() != 0 {
					t.Fatalf("unexpected report: %+v, stderr %q, error %v", got, jsonDiag.String(), err)
				}
				pairPaths := make([]string, 0, len(got.MisePairs))
				var updateVersions []string
				for _, pair := range got.MisePairs {
					pairPaths = append(pairPaths, pair.LockPath)
					for _, update := range pair.Updates {
						updateVersions = append(updateVersions, update.Locked.Before, update.Locked.After)
					}
				}
				wantUpdates := slices.Clone(tc.wantUpdates)
				if reverse {
					for i := 0; i+1 < len(wantUpdates); i += 2 {
						wantUpdates[i], wantUpdates[i+1] = wantUpdates[i+1], wantUpdates[i]
					}
				}
				if !slices.Equal(pairPaths, tc.wantPairs) || !slices.Equal(updateVersions, wantUpdates) ||
					(tc.wantDiagnostic != (len(got.Diagnostics) > 0)) {
					t.Fatalf("unexpected pairs or diagnostics: %+v", got)
				}

				if tc.fixedLockOnly {
					pair := got.MisePairs[0]
					update := pair.Updates[0]
					if len(got.Changes) != 0 || pair.Status != "available" || !slices.Equal(pair.ConfigPaths, []string{".config/mise/config.toml"}) ||
						update.Name != "maestro" || update.Requested.Changed || update.Requested.Before != "latest" || update.Requested.After != "latest" || !update.Locked.Changed {
						t.Fatalf("expected one fixed lock-only update: %+v", got)
					}
					for _, want := range []string{"tools:" + update.Name, pair.LockPath, "latest (unchanged)"} {
						if !strings.Contains(plain.String(), want) {
							t.Fatalf("missing %q in %q", want, plain.String())
						}
					}
					if want := "1 tool update\n"; !strings.HasSuffix(plain.String(), want) {
						t.Fatalf("expected suffix %q in %q", want, plain.String())
					}
				}
				if tc.jointTool != "" {
					pair := got.MisePairs[0]
					update := pair.Updates[0]
					config := tc.dirs[0] + "/mise.toml"
					if len(got.Changes) != 0 || pair.Status != "available" || !slices.Equal(pair.ConfigPaths, []string{config}) ||
						update.Name != tc.jointTool || !update.Requested.Changed || !update.Locked.Changed ||
						update.Requested.Before != wantUpdates[0] || update.Requested.After != wantUpdates[1] {
						t.Fatalf("unexpected joint update: %+v", got)
					}
					for _, want := range []string{config, pair.LockPath, "1 tool update"} {
						if !strings.Contains(plain.String(), want) {
							t.Fatalf("missing %q in %q", want, plain.String())
						}
					}
					var legacy, legacyErr bytes.Buffer
					if code := Run(t.Context(), []string{"diff", target, "--mise-lock-expanded", "--json"}, &legacy, &legacyErr); code != 0 {
						t.Fatalf("v3 exit %d: %s", code, legacyErr.String())
					}
					v3, err := report.ReadJSON(legacy.Bytes())
					if err != nil || v3.SchemaVersion != 3 || !v3.Complete || len(v3.MisePairs) != 0 || len(v3.Changes) != 1 ||
						v3.Changes[0].PackageFile != config || v3.Changes[0].DepName != tc.jointTool {
						t.Fatalf("expected only the declaration in v3: %+v, error %v", v3, err)
					}
				}

				t.Run("replay", func(t *testing.T) {
					t.Chdir(t.TempDir())
					t.Setenv("PATH", t.TempDir())
					writeFile(t, "saved.json", encoded.Bytes())
					for _, source := range []string{"saved.json", "-"} {
						var stdin strings.Reader
						if source == "-" {
							stdin.Reset(encoded.String())
						}
						var shown, showErr bytes.Buffer
						if code := runShow([]string{source}, &stdin, &shown, &showErr); code != wantExit ||
							shown.String() != plain.String() || showErr.String() != diag.String() {
							t.Fatalf("show %q: exit %d, text %q, stderr %q", source, code, shown.String(), showErr.String())
						}
					}
				})
			}

			check("--staged", false)
			testGit(t, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "after")
			after := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
			check(base+"..."+after, false)
			stageMiseDirectorySnapshot(t, tc.after, tc.before)
			check("--staged", true)
			testGit(t, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "reverse")
			check(after+"...HEAD", true)
		})
	}
}

func TestMiseLockDirectoryArguments(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"missing value", []string{"diff", "--staged", "--mise-lock-expanded", "--mise-lock-dir"}},
		{"empty", []string{"diff", "--staged", "--mise-lock-expanded", "--mise-lock-dir", ""}},
		{"absolute", []string{"diff", "--staged", "--mise-lock-expanded", "--mise-lock-dir", "/tmp/app"}},
		{"parent traversal", []string{"diff", "--staged", "--mise-lock-expanded", "--mise-lock-dir", "apps/../other"}},
		{"backslash", []string{"diff", "--staged", "--mise-lock-expanded", "--mise-lock-dir", "apps\\node"}},
		{"without expanded scope", []string{"diff", "--staged", "--mise-lock-dir", "apps/node"}},
		{"fixed lock conflict", []string{"diff", "--staged", "--mise-lock", "--mise-lock-dir", "apps/node"}},
		{"duplicate expanded flag", []string{"diff", "--staged", "--mise-lock-expanded", "--mise-lock-expanded", "--mise-lock-dir", "apps/node"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, diag bytes.Buffer
			if code := Run(t.Context(), tc.args, &out, &diag); code != 2 || out.Len() != 0 || diag.Len() == 0 {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), diag.String())
			}
		})
	}
}

func TestMiseLockDirectoryTrailingSlashDeduplicates(t *testing.T) {
	initTestRepository(t)
	config := "[tools]\nnode = '22'\n"
	if err := os.MkdirAll("apps/node", 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, "apps/node/mise.toml", []byte(config))
	writeFile(t, "apps/node/mise.lock", []byte("lockfile_version=4\n[[tools.node]]\nbackend='core:node'\nspecifiers=['22']\nversion='22.14.0'\n"))
	testGit(t, "add", "apps/node")
	commitRevision(t, "baseline")
	var out, diag bytes.Buffer
	args := []string{"diff", "--staged", "--json", "--mise-lock-expanded", "--mise-lock-dir", "apps/node/", "--mise-lock-dir", "apps/node"}
	if code := Run(t.Context(), args, &out, &diag); code != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), diag.String())
	}
	var got struct {
		SchemaVersion int      `json:"schemaVersion"`
		MiseLockDirs  []string `json:"miseLockDirs"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.SchemaVersion != 4 ||
		!slices.Equal(got.MiseLockDirs, []string{"apps/node"}) {
		t.Fatalf("unexpected normalized scope: %s (%v)", out.String(), err)
	}
}

func miseDirectoryArgs(dirs []string) []string {
	args := make([]string, 0, len(dirs)*2)
	for _, dir := range dirs {
		args = append(args, "--mise-lock-dir", dir)
	}
	return args
}

func stageMiseDirectorySnapshot(t *testing.T, previous, next map[string]string) {
	t.Helper()
	for path := range previous {
		if _, exists := next[path]; exists {
			continue
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	for path, contents := range next {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		writeFile(t, path, []byte(contents))
	}
	testGit(t, "add", "-A")
}
