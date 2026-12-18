// Package diff compares Go declarations in local file inventories.
//
// See docs/specs/internal/diff/README.md for the package specification.
package diff

import (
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

type RequirementChange struct {
	Path, Module       string
	Before, After      string
	ProjectGo          string
	Unsupported        bool
	GoCheckUnsupported bool
	ObserveAmbiguous   bool
}

func (change RequirementChange) SupportsGoCheck() bool {
	return !change.GoCheckUnsupported && (!change.Unsupported || change.ObserveAmbiguous)
}

// ComparisonIssue pairs a stable diagnostic code with its display text.
type ComparisonIssue struct {
	Code    string
	Message string
}

type Result struct {
	Requirements      []RequirementChange
	Reasons           []string
	ManifestMoves     []ManifestMove
	ManifestConflicts []ManifestConflict

	// ComparisonIssues lists paths where declaration correspondence or
	// absence is uncertain. Review-only limitations do not belong here.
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
	workspace := false
	for _, inventory := range []Inventory{before, after} {
		for name := range inventory {
			if err := validatePath(name); err != nil {
				return Result{}, err
			}
			workspace = workspace || path.Base(name) == "go.work"
		}
	}
	issues := make(map[string][]ComparisonIssue)
	reader := manifestReader{read, make(map[string]*modfile.File)}
	matches, err := matchManifestMoves(reader, before, after, changed)
	if err != nil {
		return Result{}, err
	}
	result := []RequirementChange{}
	reasons := []string{}
	from, moved := make(map[string]string), make(map[string]bool)
	for _, move := range matches.moves {
		from[move.AfterPath] = move.BeforePath
		moved[move.BeforePath] = true
	}
	ambiguous := make(map[string]bool)
	for _, conflict := range matches.conflicts {
		for _, name := range slices.Concat(conflict.BeforePaths, conflict.AfterPaths) {
			ambiguous[name] = true
		}
	}
	for _, name := range changed {
		if path.Base(name) == "go.work" {
			reasons = append(reasons, "unsupported_workspace_change: "+name)
		}
		if path.Base(name) != "go.mod" || moved[name] {
			continue
		}
		oldPath := name
		if source, ok := from[name]; ok {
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
		if beforeManifest.nonRegular {
			reasons = append(reasons, "unsupported_manifest: "+oldPath)
		}
		if afterManifest.nonRegular {
			reasons = append(reasons, "unsupported_manifest: "+name)
		}
		unsupportedDeclaration := beforeManifest.unsupported || afterManifest.unsupported
		unsupported := unsupportedDeclaration || (workspace && oldPath != name) || beforeManifest.obscured || afterManifest.obscured
		identityChanged := hadOld && hasNew && beforeManifest.owner != afterManifest.owner
		// Keep the primary terminal diagnostic first. JSON reports every cause.
		if ambiguous[name] {
			issues[name] = append(issues[name], ComparisonIssue{"ambiguous_manifest_move", "ambiguous manifest move"})
		}
		if beforeManifest.nonRegular || afterManifest.nonRegular {
			issues[name] = append(issues[name], ComparisonIssue{"non_regular_manifest", "not a regular file"})
		}
		if beforeManifest.obscured || afterManifest.obscured {
			issues[name] = append(issues[name], ComparisonIssue{"manifest_absence_unverified", "cannot confirm manifest absence"})
		}
		// A nonregular entry has no readable owner. Preserve review reasons below.
		if identityChanged && oldEntry.Regular && newEntry.Regular {
			issues[name] = append(issues[name], ComparisonIssue{"module_identity_changed", "module identity changed"})
		}
		if identityChanged {
			reasons = append(reasons, "unsupported_module_identity_change: "+name)
			unsupported = true
		}
		if unsupported {
			reasons = append(reasons, "unsupported_manifest_context: "+name)
		}
		keys := maps.Clone(beforeManifest.versions)
		maps.Copy(keys, afterManifest.versions)
		for _, key := range slices.Sorted(maps.Keys(keys)) {
			old, next := beforeManifest.versions[key], afterManifest.versions[key]
			if old == next {
				continue
			}
			result = append(result, RequirementChange{
				Path: name, Module: key, Before: old, After: next, ProjectGo: afterManifest.goVersion,
				Unsupported:        workspace || unsupported,
				GoCheckUnsupported: beforeManifest.nonRegular || afterManifest.nonRegular || ambiguous[name],
				ObserveAmbiguous:   ambiguous[name] && !workspace && !unsupportedDeclaration,
			})
		}
	}
	if len(ambiguous) != 0 {
		reasons = append(reasons, AmbiguousCorrespondence)
	}
	return Result{
		Requirements:      result,
		Reasons:           reasons,
		ManifestMoves:     matches.moves,
		ManifestConflicts: matches.conflicts,
		ComparisonIssues:  issues,
	}, nil
}

type manifestDeclarations struct {
	owner, goVersion string
	versions         map[string]string
	unsupported      bool
	nonRegular       bool
	obscured         bool
}

func readManifest(reader manifestReader, inventory Inventory, name string) (manifestDeclarations, error) {
	result := manifestDeclarations{versions: make(map[string]string)}
	value, exists := inventory[name]
	if !exists {
		result.obscured = obscuringPath(inventory, name) != ""
		return result, nil
	}
	if !value.Regular {
		result.nonRegular = true
		return result, nil
	}

	manifest, err := reader.parse(value, name)
	if err != nil {
		return result, err
	}
	result.owner = manifest.Module.Mod.Path
	if manifest.Go != nil {
		result.goVersion = manifest.Go.Version
	}
	result.unsupported = len(manifest.Replace) != 0 || len(manifest.Exclude) != 0
	for _, req := range manifest.Require {
		if _, duplicate := result.versions[req.Mod.Path]; duplicate {
			return result, fmt.Errorf("duplicate requirement in %q: %s", name, req.Mod.Path)
		}
		result.versions[req.Mod.Path] = req.Mod.Version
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
