package diff

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"
)

const (
	rootLockPath   = "mise.lock"
	miseConfigPath = ".config/mise/config.toml"
	MiseLockPath   = ".config/mise/mise.lock"
)

// IsMiseLockPath selects lockfiles for both snapshot capture and revalidation.
func (opts Options) IsMiseLockPath(name string) bool {
	if name == MiseLockPath {
		return opts.MiseLock || opts.MiseLockExpanded
	}
	if !opts.MiseLockExpanded {
		return false
	}
	if name == rootLockPath {
		return true
	}
	dir, ok := strings.CutSuffix(name, "/mise.lock")
	if !ok {
		return false
	}
	_, selected := slices.BinarySearch(opts.MiseLockDirs, dir)
	return selected
}

type LockComparison struct {
	LockPath    string
	ConfigPaths []string
	Status      string
	Updates     []ToolUpdate
}

type ToolUpdate struct {
	Name, RequestedBefore, RequestedAfter, LockedBefore, LockedAfter string
}

type lockedTool struct{ version, backend string }

type lockTools map[string]any

func readLock(r manifestReader, entry Entry) (lockTools, error) {
	raw, err := r.read(entry.ID)
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if !utf8.ValidString(raw) || toml.Unmarshal([]byte(raw), &doc) != nil {
		return nil, nil
	}
	switch doc["lockfile_version"] {
	case int64(1), int64(4):
	default:
		return nil, nil
	}
	tools, _ := doc["tools"].(map[string]any)
	return tools, nil
}

func (tools lockTools) match(name, request string) (lockedTool, string) {
	entries, ok := tools[name].([]any)
	if !ok {
		return lockedTool{}, "missing or invalid lock entry"
	}
	var found lockedTool
	for _, raw := range entries {
		entry, _ := raw.(map[string]any)
		specs, ok := entry["specifiers"].([]any)
		if !ok {
			return lockedTool{}, "invalid lock specifiers"
		}
		matches := false
		for _, spec := range specs {
			v, ok := spec.(string)
			if !ok {
				return lockedTool{}, "invalid lock specifiers"
			}
			if v == request {
				matches = true
			}
		}
		if !matches {
			continue
		}
		if rawOptions, present := entry["options"]; present {
			options, ok := rawOptions.(map[string]any)
			if !ok || len(options) != 0 {
				return lockedTool{}, "unsupported lock entry options"
			}
		}
		if found.backend != "" {
			return lockedTool{}, "multiple matching lock entries"
		}
		version, ok := entry["version"].(string)
		backend, _ := entry["backend"].(string)
		if !ok || backend == "" {
			return lockedTool{}, "invalid locked version or backend"
		}
		found = lockedTool{version, backend}
	}
	if found.backend == "" {
		return lockedTool{}, "no matching lock entry"
	}
	return found, ""
}

// Remove confirmed pairs from the local declaration maps so compareEntries
// counts only additions, removals and unpaired changes.
func (l *LockComparison) compare(r manifestReader, before, after Inventory, old, next map[dependency]string, issues map[string][]ComparisonIssue) error {
	fail := func(reason string) {
		l.Status = "incomplete"
		issues[l.LockPath] = append(issues[l.LockPath], ComparisonIssue{Code: "miseLockIncomplete", Message: reason})
	}
	a, hasA := before[l.LockPath]
	b, hasB := after[l.LockPath]
	if !hasA && !hasB {
		return nil
	}
	if !hasA || !hasB {
		fail("lockfile missing in one snapshot")
		return nil
	}
	if !a.Regular || !b.Regular {
		fail("lockfile is not a regular file")
		return nil
	}
	left, err := readLock(r, a)
	if err != nil {
		return err
	}
	right, err := readLock(r, b)
	if err != nil {
		return err
	}
	if left == nil || right == nil {
		fail("invalid or unsupported mise lockfile")
		return nil
	}
	for _, key := range slices.SortedFunc(maps.Keys(old), func(a, b dependency) int { return strings.Compare(a.name, b.name) }) {
		newRequest, exists := next[key]
		if key.section != "tools" || !exists {
			continue
		}
		request := old[key]
		from, reason := left.match(key.name, request)
		to, other := right.match(key.name, newRequest)
		if reason == "" {
			reason = other
		}
		if reason == "" && from.backend != to.backend {
			reason = "backend changed"
		}
		if reason != "" {
			fail(fmt.Sprintf("Cannot group %s: %s", strconv.Quote(key.name), reason))
			continue
		}
		if request != newRequest || from.version != to.version {
			l.Updates = append(l.Updates, ToolUpdate{key.name, request, newRequest, from.version, to.version})
		}
		delete(old, key)
		delete(next, key)
	}
	return nil
}

// Plan comparisons in lock-path order. A lock-only edit needs the unchanged
// configuration, while a configuration edit needs both recorded locks.
func (opts Options) planLocks(before, after Inventory, isChanged func(string) bool) []LockComparison {
	if !opts.MiseLockExpanded && !opts.MiseLock {
		return nil
	}
	locks := make([]LockComparison, 0, 2)
	add := func(lock string, configs ...string) {
		lockChanged := isChanged(lock)
		affected := lockChanged
		paths := []string{}
		for _, config := range configs {
			affected = affected || isChanged(config)
			_, had := before[config]
			_, has := after[config]
			if had || has || !opts.MiseLockExpanded {
				paths = append(paths, config)
			}
		}
		if opts.MiseLockExpanded && !affected {
			return
		}
		_, had := before[lock]
		_, has := after[lock]
		// A configuration on the opposite side cannot explain a changed
		// lock. Keep moves and ambiguous configurations distinct.
		if opts.MiseLockExpanded && lockChanged && len(paths) == 1 {
			_, oldConfig := before[paths[0]]
			_, newConfig := after[paths[0]]
			if (had && !oldConfig) || (has && !newConfig) {
				paths = []string{}
			}
		}
		status := "available"
		switch {
		case len(paths) != 1:
			status = "incomplete"
		case !had && !has:
			status = "unavailable"
		}
		locks = append(locks, LockComparison{LockPath: lock, ConfigPaths: paths, Status: status})
	}
	if _, selected := slices.BinarySearch(opts.MiseLockDirs, ".config/mise"); !selected || !opts.MiseLockExpanded {
		add(MiseLockPath, miseConfigPath)
	}
	if opts.MiseLockExpanded {
		add(rootLockPath, ".mise.toml", "mise.toml")
		for _, dir := range opts.MiseLockDirs {
			lock := dir + "/mise.lock"
			if lock == MiseLockPath {
				add(lock, dir+"/.mise.toml", miseConfigPath, dir+"/mise.toml")
			} else {
				add(lock, dir+"/.mise.toml", dir+"/mise.toml")
			}
		}
		slices.SortFunc(locks, func(a, b LockComparison) int { return strings.Compare(a.LockPath, b.LockPath) })
	}
	return locks
}

// Report pairing problems separately from declaration errors. A move still
// has a confirmed removal and addition at the two distinct paths.
func (l LockComparison) reportPairingIssues(before, after Inventory, issues map[string][]ComparisonIssue) {
	add := func(path, message string) {
		issues[path] = append(issues[path], ComparisonIssue{Code: "miseLockIncomplete", Message: message})
	}
	switch len(l.ConfigPaths) {
	case 0:
		add(l.LockPath, "lockfile has no corresponding configuration")
	case 3:
		add(l.LockPath, "ambiguous mise configurations")
	case 2:
		a, b := l.ConfigPaths[0], l.ConfigPaths[1]
		both := func(files Inventory) bool {
			_, hasA := files[a]
			_, hasB := files[b]
			return hasA && hasB
		}
		if both(before) || both(after) {
			if l.LockPath == rootLockPath {
				add(l.LockPath, "ambiguous root configurations")
			} else {
				add(l.LockPath, "ambiguous mise configurations")
			}
			return
		}
		if _, ok := before[b]; ok {
			a, b = b, a
		}
		add(a, "configuration moved from this path")
		add(b, "configuration moved to this path")
	}
}
