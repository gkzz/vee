// Package diff compares dependency declarations in local file inventories.
// It matches declarations and records issues in Result. The compare package
// classifies version changes and builds the report from that result.
//
// See docs/specs/internal/diff/README.md for the package specification.
package diff

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
)

// Entry identifies file content across both inventories. Equal IDs must
// denote identical content. Only regular files can supply declarations.
type Entry struct {
	ID      string
	Regular bool
}

type Inventory map[string]Entry

// A missing declaration has no type. The value itself may be an empty string.
type RequirementChange struct {
	Path, Module          string
	BeforeType, AfterType string
	Before, After         string
}

func (r RequirementChange) Manager() string {
	if manager := SpikeManager(r.Path); manager != "" {
		return manager
	}
	if IsMisePath(r.Path) {
		return "mise"
	}
	if path.Base(r.Path) == "package.json" {
		return "npm"
	}
	return "gomod"
}

// ComparisonIssue pairs a stable diagnostic code with its display text.
type ComparisonIssue struct {
	Code    string
	Message string
}

type Result struct {
	Requirements []RequirementChange

	// ComparisonIssues lists paths where declaration correspondence or
	// absence is uncertain.
	ComparisonIssues map[string][]ComparisonIssue
}

// Git paths can contain arbitrary non-NUL bytes, including invalid UTF-8.
func validatePath(name string) error {
	for part := range strings.SplitSeq(name, "/") {
		if part == "" || part == "." || part == ".." || strings.ContainsRune(part, 0) {
			return fmt.Errorf("invalid repository-relative path %q", name)
		}
	}
	return nil
}

// Compare reads manifests on demand in the supplied changed-path order.
// All paths must be slash-separated and relative to the repository root.
func Compare(before, after Inventory, changed []string, read func(id string) (string, error)) (Result, error) {
	for _, name := range changed {
		if err := validatePath(name); err != nil {
			return Result{}, err
		}
	}
	for _, inventory := range []Inventory{before, after} {
		for name := range inventory {
			if err := validatePath(name); err != nil {
				return Result{}, err
			}
		}
	}
	issues := make(map[string][]ComparisonIssue)
	reader := manifestReader{read, make(map[string]*modfile.File)}
	matches, err := matchManifestMoves(reader, before, after, changed)
	if err != nil {
		return Result{}, err
	}
	result := []RequirementChange{}
	for _, name := range changed {
		if (path.Base(name) != "go.mod" && path.Base(name) != "package.json" && !IsMisePath(name) && SpikeManager(name) == "") || matches.moved[name] {
			continue
		}
		oldPath := name
		if source, ok := matches.from[name]; ok {
			oldPath = source
		}
		oldEntry, hadOld := before[oldPath]
		newEntry, hasNew := after[name]
		beforeManifest, err := readManifest(reader, before, oldPath, "before")
		if err != nil {
			return Result{}, err
		}
		afterManifest, err := readManifest(reader, after, name, "after")
		if err != nil {
			return Result{}, err
		}
		identityChanged := hadOld && hasNew && beforeManifest.owner != afterManifest.owner
		// Keep causes in a stable order for both formats.
		if matches.ambiguous[name] {
			issues[name] = append(issues[name], ComparisonIssue{"ambiguousManifestMove", "ambiguous manifest move"})
		}
		if beforeManifest.nonRegular || afterManifest.nonRegular {
			issues[name] = append(issues[name], ComparisonIssue{"nonRegularManifest", "not a regular file"})
		}
		if beforeManifest.obscured || afterManifest.obscured {
			issues[name] = append(issues[name], ComparisonIssue{"manifestAbsenceUnverified", "cannot confirm manifest absence"})
		}
		// A nonregular entry has no readable owner.
		if identityChanged && oldEntry.Regular && newEntry.Regular {
			issues[name] = append(issues[name], ComparisonIssue{"moduleIdentityChanged", "module identity changed"})
		}
		if unsupported := miseIssues(beforeManifest.unsupported, afterManifest.unsupported); len(unsupported) > 0 {
			issues[name] = append(issues[name], unsupported...)
		}
		if len(issues[name]) != 0 {
			continue
		}
		result = append(result, compareEntries(name, beforeManifest.versions, afterManifest.versions)...)
	}
	return Result{
		Requirements:     result,
		ComparisonIssues: issues,
	}, nil
}

type dependency struct{ section, name string }

// Go and npm allow type transitions. mise has only one type.
// An exact match on either side takes priority, even for unchanged values.
func counterpart(key dependency) dependency {
	switch key.section {
	case "require":
		key.section = "indirect"
	case "indirect":
		key.section = "require"
	case "dependencies":
		key.section = "devDependencies"
	case "devDependencies":
		key.section = "dependencies"
	}
	return key
}

func compareEntries(name string, before, after map[dependency]string) []RequirementChange {
	keys := maps.Clone(before)
	maps.Copy(keys, after)
	ordered := slices.SortedFunc(maps.Keys(keys), func(a, b dependency) int {
		return cmp.Or(cmp.Compare(a.section, b.section), cmp.Compare(a.name, b.name))
	})
	var changes []RequirementChange
	for _, key := range ordered {
		old, had := before[key]
		next, has := after[key]
		row := RequirementChange{Path: name, Module: key.name, Before: old, After: next}
		if had {
			row.BeforeType = key.section
		}
		if has {
			row.AfterType = key.section
		}
		if had && has {
			if old == next {
				continue
			}
		} else {
			other := counterpart(key)
			previous, wasOther := before[other]
			_, nowOther := after[other]
			if had && nowOther && !wasOther {
				continue // Emit this transition once at the destination.
			}
			if has && wasOther && !nowOther {
				row.BeforeType = other.section
				row.Before = previous
			}
		}
		changes = append(changes, row)
	}
	return changes
}

type manifestDeclarations struct {
	unsupported []string
	owner       string
	versions    map[dependency]string
	nonRegular  bool
	obscured    bool
}

func readManifest(reader manifestReader, inventory Inventory, name, side string) (manifestDeclarations, error) {
	result := manifestDeclarations{versions: make(map[dependency]string)}
	value, exists := inventory[name]
	if !exists {
		result.obscured = obscuringPath(inventory, name) != ""
		return result, nil
	}
	if !value.Regular {
		result.nonRegular = true
		return result, nil
	}

	if manager := SpikeManager(name); manager != "" {
		raw, err := reader.read(value.ID)
		if err != nil {
			return result, err
		}
		versions, err := readSpike(manager, raw)
		if err != nil {
			return result, fmt.Errorf("invalid %s input at %q (%s): %w", manager, name, side, err)
		}
		section := "locked"
		if manager == "github-actions" {
			section = "uses"
		}
		for key, v := range versions {
			result.versions[dependency{section, key}] = v
		}
		return result, nil
	}
	if IsMisePath(name) || path.Base(name) == "package.json" {
		raw, err := reader.read(value.ID)
		if err != nil {
			return result, err
		}
		if IsMisePath(name) {
			if lockSpike() {
				v, present, err := miseMinimum(raw)
				if err != nil {
					return result, fmt.Errorf("invalid mise config at %q (%s): %w", name, side, err)
				}
				if present {
					result.versions[dependency{"min_version", "mise"}] = v
				}
			}
			if err := miseDeclarations(raw, &result); err != nil {
				return result, fmt.Errorf("invalid mise TOML at %q (%s): %w", name, side, err)
			}
			return result, nil
		}
		if err := packageDeclarations(raw, result.versions); err != nil {
			return result, fmt.Errorf("invalid package.json at %q: %w", name, err)
		}
		if runtimeSpike() {
			runtime, err := nodeRuntime(raw)
			if err != nil {
				return result, fmt.Errorf("invalid runtime declaration in %q: %w", name, err)
			}
			for key, v := range runtime {
				result.versions[dependency{"runtime", key}] = v
			}
		}
		return result, nil
	}
	manifest, err := reader.parse(value, name)
	if err != nil {
		return result, err
	}
	result.owner = manifest.Module.Mod.Path
	if runtimeSpike() {
		for key, v := range goRuntime(manifest) {
			result.versions[dependency{"runtime", key}] = v
		}
	}
	for _, req := range manifest.Require {
		key := dependency{section: "require", name: req.Mod.Path}
		if req.Indirect {
			key.section = "indirect"
		}
		_, same := result.versions[key]
		_, other := result.versions[counterpart(key)]
		if same || other {
			return result, fmt.Errorf("duplicate requirement in %q: %s", name, req.Mod.Path)
		}
		result.versions[key] = req.Mod.Version
	}
	return result, nil
}

func declarations(raw, name string) (*modfile.File, error) {
	if raw == "" {
		return nil, fmt.Errorf("empty manifest %q", name)
	}
	manifest, err := modfile.Parse(name, []byte(raw), func(_, version string) (string, error) { return version, nil })
	if err != nil {
		return nil, err
	}
	if manifest.Module == nil {
		return nil, fmt.Errorf("module directive missing in %q", name)
	}
	if manifest.Module.Mod.Path == "" {
		return nil, fmt.Errorf("empty module path in %q", name)
	}
	return manifest, nil
}
