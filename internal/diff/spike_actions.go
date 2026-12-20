package diff

import (
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// actionsLock reads the action pins recorded by gh actions-lock v0.0.3.
// The value for each action includes both its requested ref and locked commit,
// so moving a tag without changing its name is visible.
func actionsLock(raw string) (map[string]string, error) {
	var lock struct {
		Version      string              `yaml:"version"`
		Workflows    map[string][]string `yaml:"workflows"`
		Dependencies map[string]struct {
			Ref    string `yaml:"ref"`
			Commit string `yaml:"commit"`
		} `yaml:"dependencies"`
	}
	if err := yaml.Unmarshal([]byte(raw), &lock); err != nil {
		return nil, fmt.Errorf("parse actions lock: %w", err)
	}
	if lock.Version != "v0.0.3" {
		return nil, fmt.Errorf("unsupported actions lock version %q", lock.Version)
	}
	result := make(map[string]string)
	refs := make(map[string]map[string]bool)
	for _, entries := range lock.Workflows {
		for _, entry := range entries {
			name, pinned, ok := strings.Cut(entry, "@")
			if !ok || name == "" || pinned == "" {
				return nil, fmt.Errorf("invalid action reference %q", entry)
			}
			dep, ok := lock.Dependencies[entry]
			if !ok || dep.Ref == "" || dep.Commit == "" {
				return nil, fmt.Errorf("missing lock data for action %q", entry)
			}
			if refs[name] == nil {
				refs[name] = make(map[string]bool)
			}
			refs[name][dep.Ref+"\x00"+dep.Commit] = true
		}
	}
	for name, versions := range refs {
		items := make([]string, 0, len(versions))
		for pair := range versions {
			ref, commit, _ := strings.Cut(pair, "\x00")
			items = append(items, ref+"@"+commit)
		}
		sort.Strings(items)
		result[name] = strings.Join(items, ",")
	}
	return result, nil
}
