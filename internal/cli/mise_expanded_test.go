package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/report"
)

// TestMiseExpanded runs the approved root-level grouping cases through real Git
// snapshots, both diff modes, and offline replay.
func TestMiseExpanded(t *testing.T) {
	testMiseExpanded(t, false)
}

func TestMiseExpandedWithSettings(t *testing.T) {
	testMiseExpanded(t, true)
}

func testMiseExpanded(t *testing.T, withSettings bool) {
	entry := func(name, request, version, extra string) string {
		return fmt.Sprintf("[[tools.%s]]\nbackend=%q\nspecifiers=[%q]\nversion=%q\n%s", name, "core:"+name, request, version, extra)
	}
	lock := func(format int, entries ...string) string {
		return fmt.Sprintf("lockfile_version=%d\n", format) + strings.Join(entries, "")
	}
	const fixedConfig = ".config/mise/config.toml"
	const fixedLock = ".config/mise/mise.lock"
	const rootConfig = "mise.toml"
	const rootLock = "mise.lock"
	const dotConfig = ".mise.toml"
	const projectConfig = ".veerc.json"
	const nodeCfg = "[tools]\nnode = '22'\n"
	const lockOnlySettings = `{"managers":{"mise":{"lockfile":{"enabled":true}}}}`

	lockIssue := func(message string) []report.Diagnostic {
		return []report.Diagnostic{{PackageFile: rootLock, Code: "miseLockIncomplete", Message: message}}
	}
	minimumConfig := func(version string) map[string]string {
		return map[string]string{rootConfig: "min_version='" + version + "'\n" + nodeCfg, rootLock: lock(4, entry("node", "22", "22.14.0", ""))}
	}

	type nodeLock struct {
		config, lock, before, after string
	}
	cases := []struct {
		name            string
		before, after   map[string]string
		wantChanges     int
		wantStatuses    []string
		wantUpdates     []int
		wantNodeLocks   []nodeLock
		wantDiagnostics []report.Diagnostic
		wantText        []string
		move            bool
		minimum         bool
		orphan          bool
	}{
		{
			name: "two independent node lock-only updates",
			before: map[string]string{
				fixedConfig: nodeCfg, fixedLock: lock(1, entry("node", "22", "22.13.0", "")),
				rootConfig: nodeCfg, rootLock: lock(4, entry("node", "22", "22.14.0", "")),
			},
			after: map[string]string{
				fixedConfig: nodeCfg, fixedLock: lock(4, entry("node", "22", "22.14.0", "")),
				rootConfig: nodeCfg, rootLock: lock(1, entry("node", "22", "22.15.0", "")),
			},
			wantStatuses: []string{"available", "available"}, wantUpdates: []int{1, 1},
			wantNodeLocks: []nodeLock{
				{fixedConfig, fixedLock, "22.13.0", "22.14.0"},
				{rootConfig, rootLock, "22.14.0", "22.15.0"},
			},
			wantText: []string{"2 tool updates", "22.13.0", "22.14.0", "22.15.0"},
		},
		{
			name: "partial same pair failure keeps confirmed node",
			before: map[string]string{
				rootConfig: "[tools]\nnode='22'\npython='3.12'\n",
				rootLock:   lock(4, entry("node", "22", "22.13.0", ""), entry("python", "3.12", "3.12.1", "")),
			},
			after: map[string]string{
				rootConfig: "[tools]\nnode='22'\npython='3.12'\n",
				rootLock:   lock(4, entry("node", "22", "22.14.0", ""), entry("python", "3.12", "3.12.2", "options={flavor='custom'}\n")),
			},
			wantStatuses: []string{"incomplete"}, wantUpdates: []int{1},
			wantDiagnostics: lockIssue("Cannot group \"python\": unsupported lock entry options"), wantText: []string{"node", "22.13.0", "22.14.0"},
		},
		{
			name:         "configuration move",
			before:       map[string]string{rootConfig: nodeCfg, rootLock: lock(1, entry("node", "22", "22.13.0", ""))},
			after:        map[string]string{dotConfig: nodeCfg, rootLock: lock(4, entry("node", "22", "22.14.0", ""))},
			wantStatuses: []string{"incomplete"}, wantUpdates: []int{0},
			wantChanges: 2, move: true,
			wantText: []string{rootConfig, dotConfig},
		},
		{
			name:         "ambiguous root configurations",
			before:       map[string]string{rootConfig: nodeCfg, rootLock: lock(1, entry("node", "22", "22.13.0", ""))},
			after:        map[string]string{rootConfig: nodeCfg, dotConfig: nodeCfg, rootLock: lock(4, entry("node", "22", "22.14.0", ""))},
			wantStatuses: []string{"incomplete"}, wantUpdates: []int{0},
			wantChanges: 1, wantDiagnostics: lockIssue("ambiguous root configurations"), wantText: []string{rootConfig, dotConfig},
		},
		{
			name: "orphan lock", orphan: true,
			before:       nil,
			after:        map[string]string{rootLock: lock(4, entry("node", "22", "22.14.0", ""))},
			wantStatuses: []string{"incomplete"}, wantUpdates: []int{0},
			wantDiagnostics: lockIssue("lockfile has no corresponding configuration"), wantText: []string{rootLock},
		},
		{
			name:         "changed lock with configuration removed",
			before:       map[string]string{rootConfig: nodeCfg, rootLock: lock(4, entry("node", "22", "22.1", ""))},
			after:        map[string]string{rootLock: lock(4, entry("node", "22", "22.2", ""))},
			wantStatuses: []string{"incomplete"}, wantUpdates: []int{0}, orphan: true,
			wantChanges: 1, wantDiagnostics: lockIssue("lockfile has no corresponding configuration"), wantText: []string{"tools:node", rootLock},
		},
		{
			name:         "lock missing on one side",
			before:       map[string]string{rootConfig: nodeCfg, rootLock: lock(1, entry("node", "22", "22.13.0", ""))},
			after:        map[string]string{rootConfig: nodeCfg},
			wantStatuses: []string{"incomplete"}, wantUpdates: []int{0},
			wantDiagnostics: lockIssue("lockfile missing in one snapshot"), wantText: []string{rootLock},
		},
		{
			name: "minimum version enabled", minimum: true,
			before:       minimumConfig("2026.1.0"),
			after:        minimumConfig("2026.2.0"),
			wantStatuses: []string{"available"}, wantUpdates: []int{0},
			wantChanges: 1, wantText: []string{"minimum:mise"},
		},
		{
			name:         "minimum version disabled",
			before:       minimumConfig("2026.1.0"),
			after:        minimumConfig("2026.2.0"),
			wantStatuses: []string{"available"}, wantUpdates: []int{0},
			wantText: []string{"No dependency changes."},
		},
		{
			name:        "declarations without locks",
			before:      map[string]string{dotConfig: nodeCfg},
			after:       map[string]string{dotConfig: "tools.node='23'"},
			wantChanges: 1, wantStatuses: []string{"unavailable"}, wantUpdates: []int{0},
			wantText: []string{"Mise lock data unavailable for mise.lock.", "tools:node"},
		},
		{
			name:     "empty stable v3",
			wantText: []string{"No dependency changes."},
		},
	}

	for _, tc := range cases {
		for _, reverse := range []bool{false, true} {
			direction := "forward"
			before, after := tc.before, tc.after
			if reverse {
				direction, before, after = "reverse", tc.after, tc.before
			}
			t.Run(tc.name+"/"+direction, func(t *testing.T) {
				initTestRepository(t)
				if withSettings {
					settings := lockOnlySettings
					if tc.minimum {
						settings = enabledSettings
					}
					writeFile(t, projectConfig, []byte(settings))
				}
				stage := func(files map[string]string) {
					t.Helper()
					for path, contents := range files {
						if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
							t.Fatal(err)
						}
						writeFile(t, path, []byte(contents))
					}
					testGit(t, "add", "-A")
				}
				stage(before)
				testGit(t, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "before")
				base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
				for path := range before {
					if _, ok := after[path]; !ok {
						if err := os.Remove(path); err != nil {
							t.Fatal(err)
						}
					}
				}
				stage(after)
				diagnostics := tc.wantDiagnostics
				if tc.move {
					from, to := rootConfig, dotConfig
					if reverse {
						from, to = to, from
					}
					diagnostics = []report.Diagnostic{
						{PackageFile: from, Code: "miseLockIncomplete", Message: "configuration moved from this path"},
						{PackageFile: to, Code: "miseLockIncomplete", Message: "configuration moved to this path"},
					}
				}
				wantExit := 0
				if len(diagnostics) > 0 {
					wantExit = 1
				}
				run := func(minimum bool, args ...string) (string, string) {
					t.Helper()
					if minimum {
						args = append(args, "--mise-min-version")
					}
					var out, diag bytes.Buffer
					if code := Run(t.Context(), args, &out, &diag); code != wantExit {
						t.Fatalf("%v: exit %d stdout %q stderr %q", args, code, out.String(), diag.String())
					}
					return out.String(), diag.String()
				}
				check := func(target string) string {
					t.Helper()
					explicit := []string{"diff", target, "--mise-lock-expanded"}
					if withSettings {
						explicit = append(explicit, "--no-config")
					}
					text, diag := run(tc.minimum, explicit...)
					data, stderr := run(tc.minimum, append(explicit, "--json")...)
					if withSettings {
						if out, errOut := run(false, "diff", target); out != text || errOut != diag {
							t.Errorf("settings text mismatch: %q %q vs %q %q", out, errOut, text, diag)
						}
						if out, errOut := run(false, "diff", target, "--json"); out != data || errOut != stderr {
							t.Errorf("settings JSON mismatch: %q %q vs %q %q", out, errOut, data, stderr)
						}
					}
					got, err := report.ReadJSON([]byte(data))
					if err != nil || stderr != "" || got.SchemaVersion != 3 || got.Complete != (wantExit == 0) ||
						len(got.MisePairs) != len(tc.wantStatuses) || len(got.Changes) != tc.wantChanges || len(got.Diagnostics) != len(diagnostics) {
						t.Fatalf("unexpected report %s, stderr %q, error %v", data, stderr, err)
					}
					if tc.orphan && len(got.MisePairs[0].ConfigPaths) != 0 {
						t.Errorf("orphan lock linked to a configuration: %s", data)
					}
					if tc.orphan && tc.wantChanges == 1 {
						want := report.ChangeRemoved
						if reverse {
							want = report.ChangeAdded
						}
						if c := got.Changes[0]; c.ChangeType != want || c.PackageFile != rootConfig || c.DepName != "node" {
							t.Errorf("unexpected declaration %+v", c)
						}
					}
					for i, pair := range got.MisePairs {
						if pair.Status != tc.wantStatuses[i] || len(pair.Updates) != tc.wantUpdates[i] {
							t.Errorf("unexpected pair %+v", pair)
						}
						for _, u := range pair.Updates {
							if u.Name != "node" || !u.Locked.Changed || u.Requested.Changed {
								t.Errorf("expected lock-only node update: %+v", u)
							}
						}
					}
					for i, want := range tc.wantNodeLocks {
						if reverse {
							want.before, want.after = want.after, want.before
						}
						pair := got.MisePairs[i]
						if pair.LockPath != want.lock || !slices.Equal(pair.ConfigPaths, []string{want.config}) {
							t.Errorf("%s: got %v and %s, want %s and %s", target, pair.ConfigPaths, pair.LockPath, want.config, want.lock)
						}
						update := report.PairUpdate{
							Name:      "node",
							Requested: report.PairVersions{Before: "22", After: "22"},
							Locked:    report.PairVersions{Before: want.before, After: want.after, Changed: true},
						}
						if !slices.Equal(pair.Updates, []report.PairUpdate{update}) {
							t.Errorf("%s %s: got %+v, want %+v", target, want.lock, pair.Updates, update)
						}
					}
					for _, part := range tc.wantText {
						if !strings.Contains(text, part) {
							t.Errorf("missing %q in %q", part, text)
						}
					}
					for _, want := range diagnostics {
						if !slices.Contains(got.Diagnostics, want) {
							t.Errorf("missing %+v in %+v", want, got.Diagnostics)
						}
					}
					if wantExit == 1 && (strings.Contains(text, "tool update") || strings.Contains(text, "changed requirement")) {
						t.Errorf("unexpected total: %s", text)
					}
					var shown, showDiag bytes.Buffer
					if code := runShow([]string{"-"}, strings.NewReader(data), &shown, &showDiag); code != wantExit || shown.String() != text || showDiag.String() != diag {
						t.Errorf("offline replay mismatch: exit %d stdout %q stderr %q", code, shown.String(), showDiag.String())
					}
					return data
				}
				staged := check("--staged")
				testGit(t, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-qm", "after")
				if committed := check(base + "...HEAD"); committed != staged {
					t.Errorf("different reports: %s vs %s", staged, committed)
				}
			})
		}
	}
}
