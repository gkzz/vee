package staged

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
)

const AmbiguousCorrespondence = "unsupported_manifest_correspondence"

type ManifestMove struct {
	BeforePath string `json:"before_path"`
	AfterPath  string `json:"after_path"`
	Module     string `json:"module"`
	Basis      string `json:"basis"`
}

type manifestReader struct {
	gitReader
	parsed map[string]*modfile.File
}

func (r manifestReader) parse(value entry, name string) (*modfile.File, error) {
	if manifest := r.parsed[value.oid]; manifest != nil {
		return manifest, nil
	}
	raw, err := r.manifest(value, name)
	if err != nil {
		return nil, err
	}
	manifest, err := declarations(raw, name)
	if err != nil {
		return nil, err
	}
	r.parsed[value.oid] = manifest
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

func obscured(inventory map[string]entry, name string) bool {
	for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
		if inventory[parent].mode != "" {
			return true
		}
	}
	return false
}

func manifestAbsent(inventory map[string]entry, name string) bool {
	return inventory[name].mode == "" && !obscured(inventory, name)
}

func matchManifestMoves(r manifestReader, snapshot gitSnapshot, changed []string) ([]ManifestMove, map[string]bool, error) {
	inventories := [2]map[string]entry{snapshot.before, snapshot.after}
	var unmatched [2][]string
	for _, name := range changed {
		if path.Base(name) != "go.mod" {
			continue
		}
		for side, inventory := range inventories {
			if inventory[name].regular() && !inventories[1-side][name].regular() {
				unmatched[side] = append(unmatched[side], name)
			}
		}
	}
	if len(unmatched[0]) == 0 || len(unmatched[1]) == 0 {
		return nil, nil, nil
	}

	candidates := [2]map[string][]string{make(map[string][]string), make(map[string][]string)}
	for side, names := range unmatched {
		for _, name := range names {
			manifest, err := r.parse(inventories[side][name], name)
			if err != nil {
				return nil, nil, err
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
		return nil, nil, nil
	}

	// Same-path matches do not compete for a pair, but still count toward uniqueness.
	counts := [2]map[string]int{make(map[string]int), make(map[string]int)}
	identities := make(map[string]string)
	unknownIdentity := false
	for side, inventory := range inventories {
		for _, name := range slices.Sorted(maps.Keys(inventory)) {
			if path.Base(name) != "go.mod" || !inventory[name].regular() {
				continue
			}
			value := inventory[name]
			identity, known := identities[value.oid]
			if !known {
				if manifest := r.parsed[value.oid]; manifest != nil {
					identity = manifest.Module.Mod.Path
				} else {
					raw, err := r.manifest(value, name)
					if err != nil {
						return nil, nil, err
					}
					identity = moduleIdentity(raw, name)
				}
				identities[value.oid] = identity
			}
			unknownIdentity = unknownIdentity || identity == ""
			counts[side][identity]++
		}
	}

	var moves []ManifestMove
	ambiguous := make(map[string]bool)
	for _, identity := range shared {
		before, after := candidates[0][identity], candidates[1][identity]
		if !unknownIdentity && counts[0][identity] == 1 && counts[1][identity] == 1 &&
			manifestAbsent(snapshot.after, before[0]) && manifestAbsent(snapshot.before, after[0]) {
			moves = append(moves, ManifestMove{before[0], after[0], identity, "module_declaration"})
			continue
		}
		for _, name := range slices.Concat(before, after) {
			ambiguous[name] = true
		}
	}
	return moves, ambiguous, nil
}
