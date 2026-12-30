package staged

import (
	"fmt"
	"io/fs"
	"strings"
)

// ValidSettingsPath reports whether path is a canonical repository-relative
// Git path that does not escape the worktree.
func ValidSettingsPath(value string) bool {
	return value != "." && fs.ValidPath(value) && !strings.ContainsAny(value, "\\:\x00")
}

// Resolve scope before index conflict checks and lock path filtering. The
// literal path lookup also detects tree entries and symlinked files.
func (g *gitReader) baseline(id string) (map[string]entry, error) {
	if g.resolve != nil {
		if err := g.resolveBaseline(id); err != nil {
			return nil, err
		}
	}
	return g.tree(id)
}

func (g *gitReader) resolveBaseline(id string) error {
	file := g.settingsPath
	required := file != ""
	if file == "" {
		file = ".veerc.json"
	}
	if !ValidSettingsPath(file) {
		return fmt.Errorf("invalid project settings path %q", file)
	}
	settings := *g
	// Only staged comparisons already have a shared Git budget. Bound
	// revision settings reads without changing unrelated revision reads.
	if settings.budget == nil {
		settings.budget = stagedBudget()
	}
	settings.phase = "project settings"
	raw, err := settings.read("ls-tree", "--full-tree", "-z", id, "--", ":(literal)"+file)
	if err != nil {
		return fmt.Errorf("locate %s: %w", file, err)
	}
	if raw == "" {
		if required {
			return fmt.Errorf("read %s: file not found in baseline snapshot", file)
		}
		return nil
	}
	entries, err := settings.inventory(raw, false)
	if err != nil {
		return err
	}
	e := entries[file]
	if len(entries) != 1 || !e.regular() {
		return fmt.Errorf("%s must be a regular file", file)
	}
	blob, err := settings.readBlob(e.oid)
	if err != nil {
		return fmt.Errorf("read %s: %w", file, err)
	}
	options, err := g.resolve(g.options, blob)
	if err != nil {
		return fmt.Errorf("invalid %s: %w", file, err)
	}
	g.options = options
	return nil
}
