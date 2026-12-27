package diff

import (
	"fmt"
	"strings"
	"testing"
)

// BenchmarkCompareSelectedDirectories isolates in-memory lock planning and
// report generation from Git. The reader returns content-addressed strings
// directly, so measurements do not include filesystem I/O.
func BenchmarkCompareSelectedDirectories(b *testing.B) {
	for _, size := range []struct{ dirs, changed int }{{10, 100}, {100, 1000}, {1000, 10000}} {
		for _, scenario := range []string{"unrelated", "lock-only", "config-and-lock"} {
			name := fmt.Sprintf("dirs=%d/changed=%d/%s", size.dirs, size.changed, scenario)
			b.Run(name, func(b *testing.B) {
				before, after, changed, selected, read := benchmarkMiseInventories(size.dirs, size.changed, scenario)
				opts := Options{MiseLockExpanded: true, MiseLockDirs: selected}
				b.ReportAllocs()
				b.ResetTimer()
				for range b.N {
					if _, err := opts.Compare(before, after, changed, read); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

func benchmarkMiseInventories(dirs, changedCount int, scenario string) (
	before, after Inventory, changed, selected []string, read func(string) (string, error),
) {
	const configBefore = "tools.node='22'"
	const configAfter = "tools.node='23'"
	const lockBefore = "lockfile_version=1\n[[tools.node]]\nbackend='core:node'\nspecifiers=['22']\nversion='22.1.0'"
	const lockAfter = "lockfile_version=1\n[[tools.node]]\nbackend='core:node'\nspecifiers=['23']\nversion='23.1.0'"

	before = make(Inventory, dirs*2+changedCount)
	after = make(Inventory, dirs*2+changedCount)
	selected = make([]string, dirs)
	changed = make([]string, 0, changedCount)
	for i := range dirs {
		dir := fmt.Sprintf("apps/app-%04d", i)
		config := dir + "/mise.toml"
		lock := dir + "/mise.lock"
		selected[i] = dir
		before[config] = Entry{ID: configBefore, Regular: true}
		after[config] = Entry{ID: configBefore, Regular: true}
		before[lock] = Entry{ID: lockBefore, Regular: true}
		after[lock] = Entry{ID: lockBefore, Regular: true}
		switch scenario {
		case "lock-only":
			changed = append(changed, lock)
			after[lock] = Entry{ID: strings.Replace(lockBefore, "22.1.0", "22.2.0", 1), Regular: true}
		case "config-and-lock":
			changed = append(changed, config, lock)
			after[config] = Entry{ID: configAfter, Regular: true}
			after[lock] = Entry{ID: lockAfter, Regular: true}
		}
	}
	for i := len(changed); i < changedCount; i++ {
		path := fmt.Sprintf("docs/changed-%05d.txt", i)
		changed = append(changed, path)
		before[path] = Entry{ID: "old", Regular: true}
		after[path] = Entry{ID: "new", Regular: true}
	}
	return before, after, changed, selected, func(id string) (string, error) {
		return id, nil
	}
}
