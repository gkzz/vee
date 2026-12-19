// Package diff compares dependency declarations in local file inventories.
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

// Section is empty for Go. In npm an empty string is a present value,
// so absence must be tracked separately for each side.
type RequirementChange struct {
	Path, Section, Module       string
	BeforeMissing, AfterMissing bool
	Before, After               string
}

// Ecosystem identifies the declaration format. Only npm entries have a section.
func (r RequirementChange) Ecosystem() string {
	if r.Section != "" {
		return "npm"
	}
	return "go"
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
		if (path.Base(name) != "go.mod" && path.Base(name) != "package.json") || matches.moved[name] {
			continue
		}
		oldPath := name
		if source, ok := matches.from[name]; ok {
			oldPath = source
		}
		oldEntry, hadOld := before[oldPath]
		newEntry, hasNew := after[name]
		beforeManifest, err := readManifest(reader, before, oldPath)
		if err != nil {
			return Result{}, err
		}
		afterManifest, err := readManifest(reader, after, name)
		if err != nil {
			return Result{}, err
		}
		identityChanged := hadOld && hasNew && beforeManifest.owner != afterManifest.owner
		// Keep the primary terminal diagnostic first. JSON reports every cause.
		if matches.ambiguous[name] {
			issues[name] = append(issues[name], ComparisonIssue{"ambiguous_manifest_move", "ambiguous manifest move"})
		}
		if beforeManifest.nonRegular || afterManifest.nonRegular {
			issues[name] = append(issues[name], ComparisonIssue{"non_regular_manifest", "not a regular file"})
		}
		if beforeManifest.obscured || afterManifest.obscured {
			issues[name] = append(issues[name], ComparisonIssue{"manifest_absence_unverified", "cannot confirm manifest absence"})
		}
		// A nonregular entry has no readable owner.
		if identityChanged && oldEntry.Regular && newEntry.Regular {
			issues[name] = append(issues[name], ComparisonIssue{"module_identity_changed", "module identity changed"})
		}
		if len(issues[name]) != 0 {
			continue
		}
		keys := maps.Clone(beforeManifest.versions)
		maps.Copy(keys, afterManifest.versions)
		ordered := slices.SortedFunc(maps.Keys(keys), func(a, b dependency) int {
			return cmp.Or(cmp.Compare(a.section, b.section), cmp.Compare(a.name, b.name))
		})
		for _, key := range ordered {
			old, had := beforeManifest.versions[key]
			next, has := afterManifest.versions[key]
			if had == has && old == next {
				continue
			}
			result = append(result, RequirementChange{
				Path: name, Section: key.section, Module: key.name,
				Before: old, After: next,
				BeforeMissing: !had, AfterMissing: !has,
			})
		}
	}
	return Result{
		Requirements:     result,
		ComparisonIssues: issues,
	}, nil
}

type dependency struct{ section, name string }

type manifestDeclarations struct {
	owner      string
	versions   map[dependency]string
	nonRegular bool
	obscured   bool
}

func readManifest(reader manifestReader, inventory Inventory, name string) (manifestDeclarations, error) {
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

	if path.Base(name) == "package.json" {
		raw, err := reader.read(value.ID)
		if err != nil {
			return result, err
		}
		if err := packageDeclarations(raw, result.versions); err != nil {
			return result, fmt.Errorf("invalid package.json at %q: %w", name, err)
		}
		return result, nil
	}
	manifest, err := reader.parse(value, name)
	if err != nil {
		return result, err
	}
	result.owner = manifest.Module.Mod.Path
	for _, req := range manifest.Require {
		if _, duplicate := result.versions[dependency{name: req.Mod.Path}]; duplicate {
			return result, fmt.Errorf("duplicate requirement in %q: %s", name, req.Mod.Path)
		}
		result.versions[dependency{name: req.Mod.Path}] = req.Mod.Version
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
