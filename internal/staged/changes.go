// Package staged reads Go requirement changes from HEAD and the Git index.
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
}

type Changes struct {
	Head, Index  string
	Requirements []RequirementChange
	Reasons      []string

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
	changes := Changes{
		Head:     snapshot.head,
		Index:    snapshot.indexID(),
		reader:   reader,
		snapshot: snapshot,
	}
	changes.Requirements, changes.Reasons, err = compareManifests(reader, snapshot)
	return changes, err
}

// RevalidationIssue checks that the review still describes the same HEAD and index.
func (changes Changes) RevalidationIssue() string {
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

func compareManifests(g gitReader, snapshot gitSnapshot) ([]RequirementChange, []string, error) {
	result := []RequirementChange{}
	reasons := []string{}
	workspace := false
	for _, inventory := range []map[string]entry{snapshot.before, snapshot.after} {
		for name := range inventory {
			workspace = workspace || path.Base(name) == "go.work"
		}
	}
	removed, added := false, false
	for _, name := range strings.Split(snapshot.changed, "\x00") {
		if path.Base(name) == "go.work" {
			reasons = append(reasons, "unsupported_workspace_change: "+name)
		}
		if path.Base(name) != "go.mod" {
			continue
		}
		before, after := snapshot.before[name], snapshot.after[name]
		removed = removed || after.mode == ""
		added = added || before.mode == ""
		beforeManifest, err := readManifest(g, snapshot.before, name)
		if err != nil {
			return nil, nil, err
		}
		afterManifest, err := readManifest(g, snapshot.after, name)
		if err != nil {
			return nil, nil, err
		}

		// Keep one reason per non-regular side, in HEAD then index order.
		for _, manifest := range []manifestDeclarations{beforeManifest, afterManifest} {
			if manifest.nonRegular {
				reasons = append(reasons, "unsupported_manifest: "+name)
			}
		}
		unsupported := beforeManifest.unsupported || afterManifest.unsupported
		if before.mode != "" && after.mode != "" && beforeManifest.owner != afterManifest.owner {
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
			item := RequirementChange{
				Path: name, Module: key, Before: old, After: next, ProjectGo: afterManifest.goVersion,
				Unsupported:        workspace || unsupported,
				GoCheckUnsupported: beforeManifest.nonRegular || afterManifest.nonRegular,
			}
			result = append(result, item)
		}
	}
	if removed && added {
		reasons = append(reasons, "unsupported_manifest_correspondence")
		for i := range result {
			item := &result[i]
			if snapshot.before[item.Path].mode == "" || snapshot.after[item.Path].mode == "" {
				item.GoCheckUnsupported = true
			}
		}
	}
	return result, reasons, nil
}

type manifestDeclarations struct {
	owner, goVersion string
	versions         map[string]string
	unsupported      bool
	nonRegular       bool
}

func readManifest(g gitReader, inventory map[string]entry, name string) (manifestDeclarations, error) {
	result := manifestDeclarations{versions: make(map[string]string)}
	value := inventory[name]
	if value.mode == "" {
		// An ancestor symlink or submodule can hide the manifest on this side.
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			if inventory[parent].mode != "" {
				result.unsupported = true
				break
			}
		}
		return result, nil
	}
	if value.mode != "100644" && value.mode != "100755" {
		result.nonRegular = true
		return result, nil
	}

	raw, err := g.manifest(value, name)
	if err != nil {
		return result, err
	}
	manifest, err := declarations(raw, name)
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
	return manifest, nil
}
