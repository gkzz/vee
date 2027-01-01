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

	"github.com/gkzz/vee/internal/custommanager"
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
	JobID, Stage          string
	Path, Module, Task    string
	BeforeType, AfterType string
	Before, After         string
}

func (r RequirementChange) Manager() string {
	if r.BeforeType == "step" || r.AfterType == "step" {
		return "github-actions"
	}
	if r.BeforeType == "base-image" || r.AfterType == "base-image" {
		return "dockerfile"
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
	CustomName, CustomReason string
	Code                     string
	Message                  string
	Task                     *string
	DepName                  *string
	JobID, Stage             string
}

type Result struct {
	CustomNames                   []string
	Custom                        []CustomChange
	GitHubActions, Dockerfile     bool
	MiseTaskTools, MiseMinVersion bool
	MiseLockDirs                  []string
	MiseLock                      *LockComparison
	MisePairs                     []LockComparison // Non-nil for expanded scope, even when no pair changed.
	Requirements                  []RequirementChange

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

// Options selects additional declarations to compare. The zero value uses the defaults.
type Options struct {
	CustomManagers            []custommanager.Manager
	GitHubActions, Dockerfile bool
	MiseTaskTools             bool
	MiseMinVersion            bool
	MiseLock                  bool
	MiseLockExpanded          bool
	MiseLockDirs              []string // Sorted, unique subdirectories selected with expanded scope.
}

// Compare reads manifests on demand in the supplied changed-path order.
// All paths must be slash-separated and relative to the repository root.
func (opts Options) Compare(before, after Inventory, changed []string, read func(id string) (string, error)) (Result, error) {
	return Prepare(opts).Compare(before, after, changed, read)
}

// Compare evaluates the checks prepared for these snapshots.
func (plan Plan) Compare(before, after Inventory, changed []string, read func(id string) (string, error)) (Result, error) {
	return plan.CompareWithPreflight(before, after, changed, read, nil)
}

// CompareWithPreflight checks custom input sizes before reading blob contents.
// A rejected input leaves independent built-in checks subject to their own limits.
func (plan Plan) CompareWithPreflight(before, after Inventory, changed []string, read func(string) (string, error), fits func([]string) (bool, error)) (Result, error) {
	opts := plan.options
	changedCount := len(changed)
	if err := validateInputs(before, after, changed); err != nil {
		return Result{}, err
	}
	issues := make(map[string][]ComparisonIssue)
	manifests := manifestReader{read, make(map[string]*modfile.File)}
	matches, err := matchManifestMoves(manifests, before, after, changed)
	if err != nil {
		return Result{}, err
	}
	changed, locks, byConfig := opts.planPaths(before, after, changed)
	result := []RequirementChange{}
	taskMessageBytesLeft := taskDiagnosticLimit
	out := Result{ComparisonIssues: make(map[string][]ComparisonIssue),
		GitHubActions: opts.GitHubActions, Dockerfile: opts.Dockerfile,
		MiseMinVersion: opts.MiseMinVersion, MiseTaskTools: opts.MiseTaskTools,
	}
	for _, m := range opts.CustomManagers {
		out.CustomNames = append(out.CustomNames, m.Name)
	}
	slices.Sort(out.CustomNames)
	for i, name := range changed {
		selection := plan.selectChecks(name, i < changedCount)
		// Lock pairing may append unchanged configurations. Only scan changed paths.
		reader := manifests
		if len(selection.Custom) > 0 {
			// Share blobs with built-in checks without retaining other paths.
			reader.read = cachedReader(read)
			if err := out.compareCustom(name, selection.Custom, before, after, reader.read, fits); err != nil {
				return Result{}, err
			}
		}
		if selection.Direct() {
			rows, gaps, err := evaluateChecks(selection, name, before, after, reader.read)
			if err != nil {
				return Result{}, err
			}
			result = append(result, rows...)
			if len(gaps) > 0 {
				issues[name] = append(issues[name], gaps...)
			}
		}
		if !isManifestPath(name) || matches.moved[name] {
			continue
		}
		oldPath := name
		if source, ok := matches.from[name]; ok {
			oldPath = source
		}
		oldEntry, hadOld := before[oldPath]
		newEntry, hasNew := after[name]
		beforeManifest, err := opts.readManifest(reader, before, oldPath, "before")
		if err != nil {
			return Result{}, err
		}
		afterManifest, err := opts.readManifest(reader, after, name, "after")
		if err != nil {
			return Result{}, err
		}
		identityChanged := hadOld && hasNew && beforeManifest.owner != afterManifest.owner
		// Keep causes in a stable order for both formats.
		if matches.ambiguous[name] {
			issues[name] = append(issues[name], ComparisonIssue{Code: "ambiguousManifestMove", Message: "ambiguous manifest move"})
		}
		if beforeManifest.nonRegular || afterManifest.nonRegular {
			issues[name] = append(issues[name], ComparisonIssue{Code: "nonRegularManifest", Message: "not a regular file"})
		}
		if beforeManifest.obscured || afterManifest.obscured {
			issues[name] = append(issues[name], ComparisonIssue{Code: "manifestAbsenceUnverified", Message: "cannot confirm manifest absence"})
		}
		// A nonregular entry has no readable owner.
		if identityChanged && oldEntry.Regular && newEntry.Regular {
			issues[name] = append(issues[name], ComparisonIssue{Code: "moduleIdentityChanged", Message: "module identity changed"})
		}
		pathBlocked := len(issues[name]) != 0
		if unsupported := miseIssues(beforeManifest.unsupported, afterManifest.unsupported); len(unsupported) > 0 {
			issues[name] = append(issues[name], unsupported...)
		}
		fileBlocked := len(issues[name]) != 0
		if beforeManifest.invalidMinimum || afterManifest.invalidMinimum {
			// Neither side is comparable. Do not turn a valid peer into a removal or addition.
			delete(beforeManifest.versions, miseMinimum)
			delete(afterManifest.versions, miseMinimum)
			issues[name] = append(issues[name], ComparisonIssue{Code: "unsupportedMiseMinVersion", Message: "Cannot compare min_version because it is not a string."})
		}
		if lock := byConfig[name]; lock != nil {
			if fileBlocked {
				lock.Status = "incomplete"
			} else if err := lock.compare(reader, before, after, beforeManifest.versions, afterManifest.versions, issues); err != nil {
				return Result{}, err
			}
		}
		if !fileBlocked {
			result = append(result, compareEntries(name, beforeManifest.versions, afterManifest.versions)...)
		}
		if !pathBlocked && (beforeManifest.tasks != nil || afterManifest.tasks != nil) {
			rows, problems, err := compareTasks(name, beforeManifest.tasks, afterManifest.tasks, &taskMessageBytesLeft)
			if err != nil {
				return Result{}, err
			}
			result = append(result, rows...)
			if len(problems) > 0 {
				issues[name] = append(issues[name], problems...)
			}
		}
	}
	// A custom manager gap must never block built-in comparisons on the same path.
	for name, gaps := range out.ComparisonIssues {
		issues[name] = append(issues[name], gaps...)
	}
	out.ComparisonIssues = issues
	out.Requirements = result
	if opts.MiseLockExpanded {
		out.MiseLockDirs = plan.MiseLockDirs()
		out.MisePairs = locks
		for _, lock := range locks {
			lock.reportPairingIssues(before, after, issues)
		}
	} else if opts.MiseLock {
		out.MiseLock = &locks[0]
	}
	return out, nil
}

type dependency struct{ section, name string }

// Go and npm allow type transitions. mise declarations always match by type.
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
	tasks          map[string]any
	unsupported    []string
	invalidMinimum bool
	owner          string
	versions       map[dependency]string
	nonRegular     bool
	obscured       bool
}

func (opts Options) readManifest(reader manifestReader, inventory Inventory, name, side string) (manifestDeclarations, error) {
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

	if IsMisePath(name) || path.Base(name) == "package.json" {
		raw, err := reader.read(value.ID)
		if err != nil {
			return result, err
		}
		if IsMisePath(name) {
			if err := opts.miseDeclarations(raw, &result); err != nil {
				return result, fmt.Errorf("invalid mise TOML at %q (%s): %w", name, side, err)
			}
			return result, nil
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

func validateInputs(before, after Inventory, changed []string) error {
	for _, name := range changed {
		if err := validatePath(name); err != nil {
			return err
		}
	}
	for _, inventory := range []Inventory{before, after} {
		for name := range inventory {
			if err := validatePath(name); err != nil {
				return err
			}
		}
	}
	return nil
}

func (opts Options) planPaths(before, after Inventory, changed []string) ([]string, []LockComparison, map[string]*LockComparison) {
	// Fixed and root comparisons only need a bounded number of lookups.
	var index map[string]bool
	if opts.MiseLockExpanded && len(opts.MiseLockDirs) > 0 {
		index = make(map[string]bool)
		for _, name := range changed {
			if IsMisePath(name) || path.Base(name) == rootLockPath {
				index[name] = true
			}
		}
	}
	isChanged := func(name string) bool {
		if index != nil {
			return index[name]
		}
		return slices.Contains(changed, name)
	}
	locks := opts.planLocks(before, after, isChanged)
	// Detach on the first append, then reuse the private slice's spare capacity.
	changed = slices.Clip(changed)
	byConfig := make(map[string]*LockComparison)
	for i := range locks {
		lock := &locks[i]
		if lock.Status != "available" {
			continue
		}
		config := lock.ConfigPaths[0]
		byConfig[config] = lock
		if isChanged(lock.LockPath) && !isChanged(config) {
			changed = append(changed, config)
			if index != nil {
				index[config] = true
			}
		}
	}
	return changed, locks, byConfig
}
