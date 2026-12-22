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
	miseConfigPath = ".config/mise/config.toml"
	MiseLockPath   = ".config/mise/mise.lock"
)

type LockComparison struct {
	Status  string
	Updates []ToolUpdate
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
		issues[MiseLockPath] = append(issues[MiseLockPath], ComparisonIssue{"miseLockIncomplete", reason})
	}
	a, hasA := before[MiseLockPath]
	b, hasB := after[MiseLockPath]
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
