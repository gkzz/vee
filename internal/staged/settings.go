package staged

import "fmt"

// Resolve scope before index conflict checks and lock path filtering. An
// exact root lookup also sees empty trees omitted by recursive ls-tree.
func (g *gitReader) baseline(id string) (map[string]entry, error) {
	if g.resolve != nil {
		if err := g.resolveBaseline(id); err != nil {
			return nil, err
		}
	}
	return g.tree(id)
}

func (g *gitReader) resolveBaseline(id string) error {
	const file = ".veerc.json"
	settings := *g
	// Only staged comparisons already have a shared Git budget. Bound
	// revision settings reads without changing unrelated revision reads.
	if settings.budget == nil {
		settings.budget = stagedBudget()
	}
	settings.phase = "project settings"
	raw, err := settings.read("ls-tree", "--full-tree", "-z", id, "--", file)
	if err != nil {
		return fmt.Errorf("locate %s: %w", file, err)
	}
	if raw == "" {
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
