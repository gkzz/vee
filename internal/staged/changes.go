// Package staged reads Go requirement changes from staged or committed snapshots.
//
// See docs/specs/internal/staged/README.md for the package specification.
package staged

import (
	"context"
	"fmt"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
)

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

type Changes struct {
	Head, Index       string
	Requirements      []RequirementChange
	Reasons           []string
	ManifestMoves     []ManifestMove
	ManifestConflicts []ManifestConflict

	// ComparisonIssues lists paths where declaration correspondence or
	// absence is uncertain. Review-only limitations do not belong here.
	ComparisonIssues map[string][]ComparisonIssue

	reader   gitReader
	snapshot gitSnapshot
}

func ReadChanges(ctx context.Context) (Changes, error) {
	reader, err := newGitReader(ctx)
	if err != nil {
		return Changes{}, err
	}
	snapshot, err := reader.capture()
	if err != nil {
		return Changes{}, err
	}
	return compareSnapshot(reader, snapshot)
}

func compareSnapshot(reader gitReader, snapshot gitSnapshot) (Changes, error) {
	changes := Changes{
		reader:   reader,
		snapshot: snapshot,
	}
	if !snapshot.committed {
		changes.Head, changes.Index = snapshot.head, snapshot.indexID()
	}
	changes.ComparisonIssues = make(map[string][]ComparisonIssue)
	requirements, reasons, matches, err := compareManifests(reader, snapshot, changes.ComparisonIssues)
	changes.Requirements, changes.Reasons = requirements, reasons
	changes.ManifestMoves, changes.ManifestConflicts = matches.moves, matches.conflicts
	return changes, err
}

// RevalidationIssue checks that the review still describes the same HEAD and index.
func (changes Changes) RevalidationIssue() string {
	if changes.snapshot.committed {
		return ""
	}
	current, err := changes.reader.capture()
	switch {
	case err != nil:
		return "snapshot_revalidation_failed: " + err.Error()
	case !reflect.DeepEqual(changes.snapshot, current):
		return "snapshot_changed_during_review"
	default:
		return ""
	}
}

func compareManifests(g gitReader, snapshot gitSnapshot, issues map[string][]ComparisonIssue) ([]RequirementChange, []string, manifestMatches, error) {
	result := []RequirementChange{}
	reasons := []string{}
	workspace := false
	for _, inventory := range []map[string]entry{snapshot.before, snapshot.after} {
		for name := range inventory {
			workspace = workspace || path.Base(name) == "go.work"
		}
	}
	changed := strings.Split(snapshot.changed, "\x00")
	reader := manifestReader{g, make(map[string]*modfile.File)}
	matches, err := matchManifestMoves(reader, snapshot, changed)
	if err != nil {
		return nil, nil, manifestMatches{}, err
	}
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
		before, after := snapshot.before[oldPath], snapshot.after[name]
		beforeManifest, err := readManifest(reader, snapshot.before, oldPath)
		if err != nil {
			return nil, nil, manifestMatches{}, err
		}
		afterManifest, err := readManifest(reader, snapshot.after, name)
		if err != nil {
			return nil, nil, manifestMatches{}, err
		}
		if beforeManifest.nonRegular {
			reasons = append(reasons, "unsupported_manifest: "+oldPath)
		}
		if afterManifest.nonRegular {
			reasons = append(reasons, "unsupported_manifest: "+name)
		}
		unsupportedDeclaration := beforeManifest.unsupported || afterManifest.unsupported
		unsupported := unsupportedDeclaration || (workspace && oldPath != name) || beforeManifest.obscured || afterManifest.obscured
		identityChanged := before.mode != "" && after.mode != "" && beforeManifest.owner != afterManifest.owner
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
		if identityChanged && before.regular() && after.regular() {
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
	return result, reasons, matches, nil
}

type manifestDeclarations struct {
	owner, goVersion string
	versions         map[string]string
	unsupported      bool
	nonRegular       bool
	obscured         bool
}

func readManifest(reader manifestReader, inventory map[string]entry, name string) (manifestDeclarations, error) {
	result := manifestDeclarations{versions: make(map[string]string)}
	value := inventory[name]
	if value.mode == "" {
		result.obscured = obscuringPath(inventory, name) != ""
		return result, nil
	}
	if !value.regular() {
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
