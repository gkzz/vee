package diff

import (
	"slices"
	"strings"
	"testing"
)

func TestMiseLockMatching(t *testing.T) {
	const config = ".config/mise/config.toml"
	const lock = ".config/mise/mise.lock"
	const valid = "lockfile_version=1\n[[tools.node]]\nversion='22.1.0'\nbackend='core:node'\nspecifiers=['22','22.1']"
	v4 := strings.Replace(valid, "version=1", "version=4", 1)
	const other = "\n[[tools.node]]\nbackend='core:node'\nversion='20.1.0'\nspecifiers=['20']\noptions={flavor='custom'}"
	for _, tc := range []struct {
		name, left, right, status string
		grouped, plain            int
	}{
		{"request only", valid, valid, "available", 1, 0},
		{"transition with request change", valid, v4, "available", 1, 0},
		{"empty options", v4, v4 + "\n[tools.node.options]", "available", 1, 0},
		{"unrelated options", v4, v4 + other, "available", 1, 0},
		{"format 1 options", valid, valid + "\noptions={flavor='custom'}", "incomplete", 0, 1},
		{"format 1 malformed options", valid, valid + "\noptions=[]", "incomplete", 0, 1},
		{"format 4 options", v4, v4 + "\noptions={flavor='custom'}", "incomplete", 0, 1},
		{"format 4 malformed options", v4, v4 + "\noptions=false", "incomplete", 0, 1},
		{"another candidate with options", v4, v4 + "\n[[tools.node]]\nbackend='core:node'\nversion='22.1.1'\nspecifiers=['22.1']\noptions={flavor='custom'}", "incomplete", 0, 1},
		{"unsupported format", valid, strings.Replace(valid, "version=1", "version=5", 1), "incomplete", 0, 1},
		{"no locks", "", "", "unavailable", 0, 1},
		{"missing file", valid, "", "incomplete", 0, 1},
		{"missing key", valid, strings.ReplaceAll(valid, "tools.node", "tools.other"), "incomplete", 0, 1},
		{"different backend", valid, strings.ReplaceAll(valid, "core:node", "other:node"), "incomplete", 0, 1},
		{"different request", valid, strings.ReplaceAll(valid, "'22.1'", "'22.10'"), "incomplete", 0, 1},
		{"bad format", valid, "lockfile_version=2", "incomplete", 0, 1},
		{"malformed", valid, "[bad", "incomplete", 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inventory := func(v, l string) Inventory {
				files := Inventory{config: {ID: "tools.node='" + v + "'", Regular: true}}
				if l != "" {
					files[lock] = Entry{ID: l, Regular: true}
				}
				return files
			}
			a, b := inventory("22", tc.left), inventory("22.1", tc.right)
			for _, pair := range [][2]Inventory{{a, b}, {b, a}} {
				r, err := (Options{MiseLock: true}).Compare(pair[0], pair[1], []string{config, lock}, func(id string) (string, error) { return id, nil })
				if err != nil || r.MiseLock == nil || r.MiseLock.Status != tc.status || len(r.MiseLock.Updates) != tc.grouped || len(r.Requirements) != tc.plain || (len(r.ComparisonIssues) > 0) != (tc.status == "incomplete") {
					t.Fatalf("comparison: %+v lock: %+v err: %v", r, r.MiseLock, err)
				}
			}
		})
	}
}

func TestMiseLockOnlyAndReverse(t *testing.T) {
	const cfg = "tools.node='22'"
	const lock = "lockfile_version=1\n[[tools.node]]\nbackend='core:node'\nspecifiers=['22']\nversion="
	for _, pair := range [][2]string{{"22.13.0", "22.14.0"}, {"22.14.0", "22.13.0"}} {
		inventory := func(version string) Inventory {
			return Inventory{miseConfigPath: {cfg, true}, MiseLockPath: {lock + "'" + version + "'", true}}
		}
		for _, enabled := range []bool{false, true} {
			result, err := (Options{MiseLock: enabled}).Compare(inventory(pair[0]), inventory(pair[1]), []string{MiseLockPath}, func(id string) (string, error) {
				if !enabled {
					t.Fatal("default comparison read lock data")
				}
				return id, nil
			})
			if err != nil || len(result.Requirements) != 0 || len(result.ComparisonIssues) != 0 {
				t.Fatal(result, err)
			}
			if !enabled {
				if result.MiseLock != nil {
					t.Fatal(result)
				}
				continue
			}
			want := ToolUpdate{"node", "22", "22", pair[0], pair[1]}
			if result.MiseLock == nil || len(result.MiseLock.Updates) != 1 || result.MiseLock.Updates[0] != want {
				t.Fatalf("want %+v, got %+v", want, result.MiseLock)
			}
		}
	}
}

func TestExpandedRequestOnly(t *testing.T) {
	const lock = "lockfile_version=4\n[[tools.node]]\nbackend='core:node'\nspecifiers=['22','22.1']\nversion='22.1.0'"
	inventory := func(request string) Inventory {
		return Inventory{
			".mise.toml":       {"tools.node='" + request + "'", true},
			"mise.lock":        {lock, true},
			"nested/mise.lock": {"unrelated", true},
		}
	}
	r, err := (Options{MiseLockExpanded: true}).Compare(inventory("22"), inventory("22.1"), []string{".mise.toml"}, func(id string) (string, error) {
		if id == "unrelated" {
			t.Fatal("read nested lock")
		}
		return id, nil
	})
	if err != nil || len(r.MisePairs) != 1 || len(r.Requirements) != 0 || len(r.ComparisonIssues) != 0 {
		t.Fatalf("unexpected result %+v, %v", r, err)
	}
	want := ToolUpdate{"node", "22", "22.1", "22.1.0", "22.1.0"}
	if got := r.MisePairs[0].Updates; len(got) != 1 || got[0] != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestExpandedKeepsOtherPairOnFailure(t *testing.T) {
	const config = "tools.node='22'"
	const lock = "lockfile_version=4\n[[tools.node]]\nbackend='core:node'\nspecifiers=['22']\nversion="
	before := Inventory{
		miseConfigPath: {config, true},
		MiseLockPath:   {lock + "'22.1'", true},
		"mise.toml":    {config, true},
		"mise.lock":    {lock + "'22.1'", true},
	}
	after := Inventory{
		miseConfigPath: {config, true},
		MiseLockPath:   {lock + "'22.2'", true},
		"mise.toml":    {config, true},
	}
	r, err := (Options{MiseLockExpanded: true}).Compare(before, after, []string{"mise.lock", MiseLockPath}, func(id string) (string, error) { return id, nil })
	if err != nil || len(r.MisePairs) != 2 || len(r.Requirements) != 0 || len(r.ComparisonIssues["mise.lock"]) != 1 {
		t.Fatalf("unexpected result %+v, %v", r, err)
	}
	fixed, root := r.MisePairs[0], r.MisePairs[1]
	if fixed.LockPath != MiseLockPath || len(fixed.Updates) != 1 || fixed.Updates[0].LockedAfter != "22.2" || root.Status != "incomplete" || len(root.Updates) != 0 {
		t.Fatalf("unexpected pairs %+v", r.MisePairs)
	}
}

func TestSelectedLockOnlyPreservesCallerPaths(t *testing.T) {
	before, after, changed, dirs, read := benchmarkMiseInventories(2, 2, "lock-only")
	paths := append(changed, "sentinel", "sentinel")
	paths[0], paths[1] = paths[1], paths[0]
	want := slices.Clone(paths)
	opts := Options{MiseLockExpanded: true, MiseLockDirs: dirs}
	got, err := opts.Compare(before, after, paths[:2], read)
	if err != nil || !slices.Equal(paths, want) {
		t.Fatalf("paths %v, want %v, error %v", paths, want, err)
	}
	if len(got.MisePairs) != 2 {
		t.Fatalf("pairs: %+v", got.MisePairs)
	}
	for i, pair := range got.MisePairs {
		if pair.LockPath != dirs[i]+"/mise.lock" || len(pair.Updates) != 1 {
			t.Fatalf("pair %d: %+v", i, pair)
		}
	}
}
