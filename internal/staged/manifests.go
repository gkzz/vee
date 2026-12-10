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

type ManifestConflict struct {
	Module      string          `json:"module"`
	BeforePaths []string        `json:"before_paths"`
	AfterPaths  []string        `json:"after_paths"`
	Causes      []ManifestCause `json:"causes"`
}

type ManifestCause struct {
	Reason      string   `json:"reason"`
	BeforePaths []string `json:"before_paths,omitempty"`
	AfterPaths  []string `json:"after_paths,omitempty"`
}

type manifestMatches struct {
	moves     []ManifestMove
	conflicts []ManifestConflict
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

func obscuringPath(inventory map[string]entry, name string) string {
	for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
		if inventory[parent].mode != "" {
			return parent
		}
	}
	return ""
}

func absenceBlocker(inventory map[string]entry, name string) string {
	if inventory[name].mode != "" {
		return name
	}
	return obscuringPath(inventory, name)
}

func matchManifestMoves(r manifestReader, snapshot gitSnapshot, changed []string) (manifestMatches, error) {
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
	pathsByIdentity := [2]map[string][]string{make(map[string][]string), make(map[string][]string)}
	identities := make(map[string]string)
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
						return manifestMatches{}, err
					}
					identity = moduleIdentity(raw, name)
				}
				identities[value.oid] = identity
			}
			pathsByIdentity[side][identity] = append(pathsByIdentity[side][identity], name)
		}
	}

	var matches manifestMatches
	for _, identity := range shared {
		before, after := candidates[0][identity], candidates[1][identity]
		conflict := ManifestConflict{Module: identity, BeforePaths: before, AfterPaths: after}
		duplicates := ManifestCause{Reason: "duplicate_module_identity"}
		if paths := pathsByIdentity[0][identity]; len(paths) > 1 {
			duplicates.BeforePaths = paths
		}
		if paths := pathsByIdentity[1][identity]; len(paths) > 1 {
			duplicates.AfterPaths = paths
		}
		if len(duplicates.BeforePaths)+len(duplicates.AfterPaths) != 0 {
			conflict.Causes = append(conflict.Causes, duplicates)
		}
		if beforeUnknown, afterUnknown := pathsByIdentity[0][""], pathsByIdentity[1][""]; len(beforeUnknown)+len(afterUnknown) != 0 {
			conflict.Causes = append(conflict.Causes, ManifestCause{"unknown_module_identity", beforeUnknown, afterUnknown})
		}
		blockedBefore := absenceBlockers(snapshot.before, after)
		blockedAfter := absenceBlockers(snapshot.after, before)
		if len(blockedBefore)+len(blockedAfter) != 0 {
			conflict.Causes = append(conflict.Causes, ManifestCause{"manifest_absence_unverified", blockedBefore, blockedAfter})
		}
		if len(conflict.Causes) != 0 {
			matches.conflicts = append(matches.conflicts, conflict)
			continue
		}
		matches.moves = append(matches.moves, ManifestMove{before[0], after[0], identity, "module_declaration"})
	}
	return matches, nil
}

func absenceBlockers(inventory map[string]entry, paths []string) []string {
	blockers := make(map[string]bool)
	for _, name := range paths {
		if blocker := absenceBlocker(inventory, name); blocker != "" {
			blockers[blocker] = true
		}
	}
	return slices.Sorted(maps.Keys(blockers))
}
