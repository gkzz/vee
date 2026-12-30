package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/diff"
	"github.com/gkzz/vee/internal/report"
)

// Load the published example before initTestRepository changes directory.
func settingsExample(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "usage", "examples", "project-settings", name, ".veerc.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

const disabledSettings = `{"managers":{"mise":{"lockfile":{"enabled":false},"minVersion":{"enabled":false}}}}`

func TestSettingsBaseline(t *testing.T) {
	enabledSettings := settingsExample(t, "minimum-version-and-lockfiles")
	for _, tc := range []struct {
		name, before, after string
		version             int
	}{
		{"invalid target", enabledSettings, "{", 3},
		{"disable", enabledSettings, disabledSettings, 3},
		{"delete", enabledSettings, "", 3},
		{"add", "", enabledSettings, 1},
		{"empty", "{}", enabledSettings, 1},
		{"unset", `{"managers":{"mise":{"lockfile":{}}}}`, enabledSettings, 1},
		{"disabled", disabledSettings, enabledSettings, 1},
		{"minimum only", settingsExample(t, "minimum-version"), "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			initTestRepository(t)
			stage := func(settings, version, minimum string) {
				if settings != "" {
					writeFile(t, ".veerc.json", []byte(settings))
				} else if err := os.Remove(".veerc.json"); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
				writeFile(t, "mise.toml", []byte("min_version='"+minimum+"'\n[tools]\nnode='22'\n"))
				writeFile(t, "mise.lock", []byte("lockfile_version=4\n[[tools.node]]\nbackend='core:node'\nspecifiers=['22']\nversion='"+version+"'\n"))
				testGit(t, "add", "-A")
			}
			commit := func() { testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "snapshot") }
			stage(tc.before, "22.1.0", "2025.1.0")
			commit()
			testGit(t, "branch", "baseline")
			// Isolate the lock update when expanded checks are enabled.
			minimum := "2025.2.0"
			if tc.version == 3 {
				minimum = "2025.1.0"
			}
			stage(tc.after, "22.2.0", minimum)
			writeFile(t, ".veerc.json", []byte("invalid"))
			check := func(target string, version int, flags ...string) string {
				t.Helper()
				var out, diag bytes.Buffer
				code := Run(t.Context(), append([]string{"diff", target, "--json"}, flags...), &out, &diag)
				r, err := report.ReadJSON(out.Bytes())
				if code != 0 || diag.Len() != 0 || err != nil || int(r.SchemaVersion) != version || !r.Complete {
					t.Fatalf("%s %v: %d %s %s %v", target, flags, code, out.String(), diag.String(), err)
				}
				if version == 3 && (len(r.MisePairs) != 1 || len(r.MisePairs[0].Updates) != 1 || !r.MisePairs[0].Updates[0].Locked.Changed) {
					t.Fatal(out.String())
				}
				wantMin := minimum != "2025.1.0" && (tc.name == "minimum only" && slices.Contains(flags, "--config") || slices.Contains(flags, "--mise-min-version"))
				if (len(r.Changes) == 1) != wantMin || len(r.Changes) > 1 {
					t.Fatal(out.String())
				}
				return out.String()
			}
			check("--staged", 1)
			staged := check("--staged", tc.version, "--config")
			if tc.name == "minimum only" && staged != check("--staged", 1, "--mise-min-version") {
				t.Fatal("minimum differs from explicit CLI")
			}
			check("--staged", 2, "--config", "--mise-lock")
			check("--staged", 3, "--config", "--mise-lock-expanded", "--mise-min-version")
			commit()
			testGit(t, "branch", "target")
			if tc.name == "invalid target" {
				var out, diag bytes.Buffer
				code := Run(t.Context(), []string{"diff", "HEAD...HEAD", "--config", "--json"}, &out, &diag)
				if code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), ".veerc.json") {
					t.Fatalf("candidate validation: %d %s %s", code, out.String(), diag.String())
				}
			}
			stage(tc.after, "22.2.0", minimum)
			testGit(t, "switch", "-q", "baseline")
			// Make the left tip differ from the merge base.
			writeFile(t, ".veerc.json", []byte("invalid left"))
			testGit(t, "add", ".veerc.json")
			commit()
			check("HEAD...target", 1)
			check("HEAD...target", 2, "--config", "--mise-lock")
			for _, work := range []string{"invalid work", "{}"} {
				writeFile(t, ".veerc.json", []byte(work))
				if got := check("HEAD...target", tc.version, "--config"); got != staged {
					t.Fatalf("revision %s staged %s", got, staged)
				}
			}
		})
	}
}

func TestInvalidSettings(t *testing.T) {
	for _, bad := range []string{
		"", "{", "null", "[]", "{} {}", `{"managers":null}`, `{"managers":{"npm":{}}}`,
		`{"managers":{"mise":{"lockifle":{}}}}`, `{"managers":{"mise":{"lockfile":true}}}`,
		`{"managers":{"mise":{"lockfile":{"enabled":null}}}}`,
		`{"managers":{"mise":{"lockfile":{"enabled":"true"}}}}`,
		`{"managers":{"mise":{"lockfile":{"enabled":true,"enabled":false}}}}`,
		`{"managers":{},"mana\u0067ers":{}}`, `{"schemaVersion":3}`, `{"Managers":{}}`,
		`{"managers":{"mise":{"lockfile":{"scope":"root"}}}}`,
		`{"managers":{"mise":{"lockfile":{"directories":"apps/web"}}}}`,
		`{"managers":{"mise":{"lockfile":{"enabled":false,"directories":[]}}}}`,
		`{"managers":{"mise":{"lockfile":{"enabled":false,"directories":["apps/web"]}}}}`,
		`{"managers":{"mise":{"lockfile":{"directories":["apps/../web"]}}}}`,
		`{"managers":{"mise":{"taskTools":{"enabled":1}}}}`,
		`{"managers":{"github-actions":{"step":{"enabled":null}}}}`,
		`{"managers":{"dockerfile":{"baseImage":{"enabled":"true"}}}}`,
	} {
		if _, err := parseSettings(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestResolveSettingsScope(t *testing.T) {
	settings := `{"managers":{"mise":{"taskTools":{"enabled":true},"minVersion":{"enabled":true},"lockfile":{"enabled":true,"directories":["services/api","apps/web","apps/web"]}},"github-actions":{"step":{"enabled":true}},"dockerfile":{"baseImage":{"enabled":true}}}}`
	resolved, err := resolveSettings(diff.Options{}, settings)
	if err != nil {
		t.Fatal(err)
	}
	if !resolved.MiseTaskTools || !resolved.MiseMinVersion || !resolved.MiseLockExpanded || !resolved.GitHubActions || !resolved.Dockerfile || !slices.Equal(resolved.MiseLockDirs, []string{"apps/web", "services/api"}) {
		t.Fatalf("resolved settings %#v", resolved)
	}

	resolved, err = resolveSettings(diff.Options{MiseLockExpanded: true, MiseLockDirs: []string{"custom"}, GitHubActions: true}, settings)
	if err != nil || !slices.Equal(resolved.MiseLockDirs, []string{"custom"}) || !resolved.GitHubActions {
		t.Fatalf("explicit options did not take precedence: %#v, %v", resolved, err)
	}
	resolved, err = resolveSettings(diff.Options{MiseLock: true}, settings)
	if err != nil || resolved.MiseLockExpanded || len(resolved.MiseLockDirs) != 0 {
		t.Fatalf("fixed lock mode inherited expanded settings: %#v, %v", resolved, err)
	}
}

func TestSettingsReadFailure(t *testing.T) {
	for _, kind := range []string{"typo", "empty", "malformed", "wrong type", "directory", "symlink", "missing blob"} {
		t.Run(kind, func(t *testing.T) {
			initTestRepository(t)
			const file = ".veerc.json"
			switch kind {
			case "malformed":
				writeFile(t, file, []byte("{"))
			case "wrong type":
				writeFile(t, file, []byte(`{"managers":{"mise":{"lockfile":true}}}`))
			case "empty":
				writeFile(t, file, nil)
			case "directory":
				if err := os.Mkdir(file, 0700); err != nil {
					t.Fatal(err)
				}
				writeFile(t, file+"/child", []byte("{}"))
			case "symlink":
				writeFile(t, "valid", []byte("{}"))
				if err := os.Symlink("valid", file); err != nil {
					t.Skip(err)
				}
			default:
				writeFile(t, file, []byte(`{"managers":{"mise":{"lockifle":{}}}}`))
			}
			testGit(t, "add", "-A")
			testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "before")
			if kind == "missing blob" {
				id := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD:"+file)))
				if err := os.Remove(".git/objects/" + id[:2] + "/" + id[2:]); err != nil {
					t.Fatal(err)
				}
			}
			for _, target := range []string{"--staged", "HEAD...HEAD"} {
				var out, diag bytes.Buffer
				if code := Run(t.Context(), []string{"diff", target, "--json"}, &out, &diag); code != 0 || diag.Len() != 0 || out.Len() == 0 {
					t.Fatalf("without opt-in: %d %s %s", code, out.String(), diag.String())
				}
				out.Reset()
				code := Run(t.Context(), []string{"diff", "--config", target, "--mise-lock-expanded", "--mise-min-version", "--json"}, &out, &diag)
				if code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), file) {
					t.Fatalf("%d %s %s", code, out.String(), diag.String())
				}
				if kind == "missing blob" && !strings.Contains(diag.String(), "read .veerc.json") {
					t.Fatal(diag.String())
				}
			}
		})
	}
}

func TestSettingsHiddenPair(t *testing.T) {
	enabledSettings := settingsExample(t, "minimum-version-and-lockfiles")
	for _, tc := range []struct {
		name, request, locked, format string
	}{
		{"request only", "22.14", "22.14.0", "4"},
		{"joint", "22.14", "22.14.1", "4"},
		{"lock only", "22", "22.14.1", "4"},
		{"unsupported", "22", "22.14.1", "5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			initTestRepository(t)
			writeFile(t, ".veerc.json", []byte(enabledSettings))
			stage := func(request, locked, format string) {
				writeFile(t, ".mise.toml", []byte("[tools]\nnode='"+request+"'\n"))
				writeFile(t, "mise.lock", []byte("lockfile_version="+format+"\n[[tools.node]]\nbackend='core:node'\nspecifiers=['22','22.14']\nversion='"+locked+"'\n"))
				testGit(t, "add", "-A")
			}
			stage("22", "22.14.0", "4")
			testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "before")
			stage(tc.request, tc.locked, tc.format)
			var out, diag bytes.Buffer
			code := Run(t.Context(), []string{"diff", "--staged", "--config", "--json"}, &out, &diag)
			r, err := report.ReadJSON(out.Bytes())
			if err != nil || diag.Len() != 0 || r.SchemaVersion != 3 || len(r.MisePairs) != 1 {
				t.Fatalf("%s %s %v", out.String(), diag.String(), err)
			}
			if tc.format == "5" {
				if code != 1 || r.Complete || len(r.Diagnostics) == 0 {
					t.Fatal(out.String())
				}
				return
			}
			updates := r.MisePairs[0].Updates
			if code != 0 || !r.Complete || len(updates) != 1 || updates[0].Requested.Changed != (tc.request != "22") || updates[0].Locked.Changed != (tc.locked != "22.14.0") {
				t.Fatal(out.String())
			}
		})
	}
}

func TestSettingsLimitAndOptIn(t *testing.T) {
	enabledSettings := settingsExample(t, "minimum-version-and-lockfiles")
	for _, size := range []int{1 << 20, 1<<20 + 1} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			initTestRepository(t)
			writeFile(t, ".veerc.json", []byte(enabledSettings+strings.Repeat(" ", size-len(enabledSettings))))
			testGit(t, "add", ".veerc.json")
			testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
			if err := os.Mkdir("sub", 0700); err != nil {
				t.Fatal(err)
			}
			t.Chdir("sub")
			for _, target := range []string{"--staged", "HEAD...HEAD"} {
				for _, optIn := range []bool{false, true} {
					args := []string{"diff", target, "--json"}
					if optIn {
						args = append(args, "--config")
					}
					var out, diag bytes.Buffer
					code := Run(t.Context(), args, &out, &diag)
					if size > 1<<20 && optIn {
						if code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), ".veerc.json") || !strings.Contains(diag.String(), "limit") {
							t.Fatalf("%v %d %s %s", args, code, out.String(), diag.String())
						}
						continue
					}
					r, err := report.ReadJSON(out.Bytes())
					want := 3
					if !optIn {
						want = 1
					}
					if code != 0 || err != nil || int(r.SchemaVersion) != want || diag.Len() != 0 {
						t.Fatalf("%v %d %s %s", args, code, out.String(), diag.String())
					}
				}
			}
		})
	}
}

func TestSettingsIgnoreNestedFiles(t *testing.T) {
	enabledSettings := settingsExample(t, "minimum-version-and-lockfiles")
	for _, tc := range []struct {
		name    string
		root    string
		version int
	}{
		{"nested only", "", 1},
		{"root and nested", enabledSettings, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			initTestRepository(t)
			files := map[string]string{"sub/.veerc.json": "invalid"}
			if tc.root != "" {
				files[".veerc.json"] = tc.root
			}
			stageFiles(t, files)
			commitRevision(t, "baseline")
			for _, dir := range []string{".", "sub"} {
				t.Run(dir, func(t *testing.T) {
					t.Chdir(dir)
					for _, target := range []string{"--staged", "HEAD...HEAD"} {
						var out, diag bytes.Buffer
						code := Run(t.Context(), []string{"diff", target, "--config", "--json"}, &out, &diag)
						r, err := report.ReadJSON(out.Bytes())
						if code != 0 || diag.Len() != 0 || err != nil || !r.Complete || int(r.SchemaVersion) != tc.version {
							t.Fatalf("%s: want v%d, got exit %d stdout %s stderr %s error %v", target, tc.version, code, out.String(), diag.String(), err)
						}
					}
				})
			}
		})
	}
}

func TestSettingsDirectoryUnicode(t *testing.T) {
	const prefix = `{"managers":{"mise":{"lockfile":{"enabled":true,"directories":["apps/`
	const suffix = `"]}}}}`
	for _, invalid := range []string{"\xff", `\ud800`, `\udc00`, `\ud800\u0041`} {
		if _, err := parseSettings(prefix + invalid + suffix); err == nil {
			t.Errorf("accepted malformed directory %q", invalid)
		}
	}
	for input, want := range map[string]string{`\ud83d\ude80`: "apps/🚀", "�": "apps/�"} {
		got, err := resolveSettings(diff.Options{}, prefix+input+suffix)
		if err != nil || !slices.Equal(got.MiseLockDirs, []string{want}) {
			t.Errorf("directory %q: got %q, %v, want %q", input, got.MiseLockDirs, err, want)
		}
	}
}
