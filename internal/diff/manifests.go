package diff

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
)

type manifestMatches struct {
	from      map[string]string // destination to source
	moved     map[string]bool   // sources already paired with a destination
	ambiguous map[string]bool
}

type manifestReader struct {
	read   func(string) (string, error)
	parsed map[string]*modfile.File
}

func (r manifestReader) parse(value Entry, name string) (*modfile.File, error) {
	if manifest := r.parsed[value.ID]; manifest != nil {
		return manifest, nil
	}
	raw, err := r.read(value.ID)
	if err != nil {
		return nil, err
	}
	manifest, err := declarations(raw, name)
	if err != nil {
		return nil, err
	}
	r.parsed[value.ID] = manifest
	return manifest, nil
}

// ParseLax ignores unknown directives but still validates these four. Relabel
// them without changing the file's line or block structure.
var unrelatedDirective = regexp.MustCompile(`(?m)^([ \t\r]*)(go|require|retract|ignore)([ \t\r(]|//|$)`)

func moduleIdentity(raw, name string) string {
	input := unrelatedDirective.ReplaceAllString(raw, "${1}vee-identity-${2}${3}")
	manifest, err := modfile.ParseLax(name, []byte(input), nil)
	if err != nil || manifest.Module == nil {
		return ""
	}
	if line := manifest.Module.Syntax; line.InBlock {
		// A single token inside a module block is a path, even if it
		// happens to have the same spelling as a directive.
		original := strings.Split(raw, "\n")[line.Start.Line-1]
		module, err := declarations("module "+strings.TrimSpace(original)+"\n", name)
		if err != nil {
			return ""
		}
		return module.Module.Mod.Path
	}
	return manifest.Module.Mod.Path
}

func obscuringPath(inventory Inventory, name string) string {
	for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
		if _, exists := inventory[parent]; exists {
			return parent
		}
	}
	return ""
}

func matchManifestMoves(r manifestReader, oldFiles, newFiles Inventory, changed []string) (manifestMatches, error) {
	inventories := [2]Inventory{oldFiles, newFiles}
	var unmatched [2][]string
	for _, name := range changed {
		if path.Base(name) != "go.mod" {
			continue
		}
		for side, inventory := range inventories {
			if inventory[name].Regular && !inventories[1-side][name].Regular {
				unmatched[side] = append(unmatched[side], name)
			}
		}
	}
	if len(unmatched[0]) == 0 || len(unmatched[1]) == 0 {
		return manifestMatches{}, nil
	}

	candidates := [2]map[string][]string{make(map[string][]string), make(map[string][]string)}
	for side, names := range unmatched {
		for _, name := range names {
			manifest, err := r.parse(inventories[side][name], name)
			if err != nil {
				return manifestMatches{}, err
			}
			identity := manifest.Module.Mod.Path
			candidates[side][identity] = append(candidates[side][identity], name)
		}
	}
	var shared []string
	for _, identity := range slices.Sorted(maps.Keys(candidates[0])) {
		if len(candidates[1][identity]) != 0 {
			shared = append(shared, identity)
		}
	}
	if len(shared) == 0 {
		return manifestMatches{}, nil
	}

	// Same-path matches do not compete for a pair, but still count toward uniqueness.
	counts := [2]map[string]int{make(map[string]int), make(map[string]int)}
	identities := make(map[string]string)
	for side, inventory := range inventories {
		for _, name := range slices.Sorted(maps.Keys(inventory)) {
			if path.Base(name) != "go.mod" || !inventory[name].Regular {
				continue
			}
			value := inventory[name]
			identity, known := identities[value.ID]
			if !known {
				if manifest := r.parsed[value.ID]; manifest != nil {
					identity = manifest.Module.Mod.Path
				} else {
					raw, err := r.read(value.ID)
					if err != nil {
						return manifestMatches{}, err
					}
					identity = moduleIdentity(raw, name)
				}
				identities[value.ID] = identity
			}
			counts[side][identity]++
		}
	}

	matches := manifestMatches{
		from: make(map[string]string), moved: make(map[string]bool), ambiguous: make(map[string]bool),
	}
	for _, identity := range shared {
		before, after := candidates[0][identity], candidates[1][identity]
		// An unreadable identity anywhere could hide another candidate.
		source, destination := before[0], after[0]
		if counts[0][identity] != 1 || counts[1][identity] != 1 ||
			counts[0][""] != 0 || counts[1][""] != 0 ||
			!absent(oldFiles, destination) || !absent(newFiles, source) {
			for _, name := range slices.Concat(before, after) {
				matches.ambiguous[name] = true
			}
			continue
		}
		matches.from[destination] = source
		matches.moved[source] = true
	}
	return matches, nil
}

func absent(inventory Inventory, name string) bool {
	_, exists := inventory[name]
	return !exists && obscuringPath(inventory, name) == ""
}
