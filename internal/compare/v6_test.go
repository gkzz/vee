package compare

import (
	"slices"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/diff"
	"github.com/gkzz/vee/internal/report"
)

func TestBuildV6EffectiveScope(t *testing.T) {
	for _, tasks := range []bool{false, true} {
		for _, minimum := range []bool{false, true} {
			for _, mode := range []string{"", "fixed", "expanded", "directories"} {
				opts := diff.Options{MiseTaskTools: tasks, MiseMinVersion: minimum, MiseLock: mode == "fixed", MiseLockExpanded: mode == "expanded" || mode == "directories"}
				if mode == "directories" {
					opts.MiseLockDirs = []string{"apps/web"}
				}
				result, err := opts.Compare(nil, nil, nil, nil)
				if err != nil {
					t.Fatal(err)
				}
				if result.MiseMinVersion != minimum {
					t.Errorf("lost minimum option: %+v", opts)
				}
				r := BuildV6(result)
				if r.Replay == nil {
					t.Fatalf("missing scope: %+v", opts)
				}
				output, err := r.JSONV6()
				if err != nil {
					t.Fatal(err)
				}
				replay, err := report.ReadV6([]byte(output))
				if err != nil {
					t.Fatal(err)
				}
				wantMode := mode
				if mode == "directories" {
					wantMode = "expanded"
				}
				checks := replay.Replay.Enabled
				if slices.Contains(checks, "mise.minimum") != minimum || slices.Contains(checks, "mise.task-tools") != tasks || slices.Contains(checks, "mise.lockfile") != (mode != "") || replay.Replay.LockMode != wantMode || !slices.Equal(replay.MiseLockDirs, opts.MiseLockDirs) || r.Text() != replay.Text() {
					t.Fatalf("wrong scope for %+v: %s", opts, output)
				}
			}
		}
	}
}

func TestV6LockGroups(t *testing.T) {
	const config = ".config/mise/config.toml"
	const lock = "lockfile_version=1\n[[tools.node]]\nbackend='core:node'\nspecifiers=['22']\nversion="
	for _, expanded := range []bool{false, true} {
		for _, blocked := range []bool{false, true} {
			opts := diff.Options{MiseLock: !expanded, MiseLockExpanded: expanded}
			inventory := func(value, version string) diff.Inventory {
				return diff.Inventory{config: {ID: value, Regular: true}, diff.MiseLockPath: {ID: lock + version, Regular: true}}
			}
			before := inventory("tools.node='22'", "'22.0.1'")
			after := inventory("tools.node='22'", "'22.0.2'")
			if blocked {
				after[config] = diff.Entry{ID: "tools.node=['22']", Regular: true}
			}
			result, err := opts.Compare(before, after, []string{config, diff.MiseLockPath}, func(id string) (string, error) { return id, nil })
			if err != nil {
				t.Fatal(err)
			}
			legacy := Build(result)
			r := BuildV6(result)
			output, err := r.JSONV6()
			if err != nil {
				t.Fatal(err)
			}
			replay, err := report.ReadV6([]byte(output))
			if err != nil || r.Text() != replay.Text() {
				t.Fatalf("replay mismatch: %v", err)
			}
			if blocked {
				if replay.Complete || len(legacy.Diagnostics) != 1 || len(replay.Diagnostics) != 2 || replay.Diagnostics[1].Code != "miseLockIncomplete" || replay.Diagnostics[1].PackageFile != diff.MiseLockPath {
					t.Fatal(output)
				}
			} else if !replay.Complete || len(replay.Changes) != 0 || !strings.Contains(replay.Text(), "1 tool update") {
				t.Fatal(output)
			}
		}
	}
}
