package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	goCheck       = "gomod.requirements"
	npmCheck      = "npm.dependencies"
	toolsCheck    = "mise.tools"
	minCheck      = "mise.minimum"
	taskCheck     = "mise.task-tools"
	lockCheck     = "mise.lockfile"
	workflowCheck = "github-actions.step"
	imageCheck    = "dockerfile.base-image"
)

var initialChecks = []string{goCheck, npmCheck, toolsCheck, minCheck, taskCheck, lockCheck, workflowCheck, imageCheck}

type ReplayScope struct {
	CustomNames []string
	Enabled     []string
	LockMode    string
}

type raw = json.RawMessage
type targets map[string]any

// Keep field names exact. Only raw targets may defer null handling.
func decodeRecord(data raw, required, optional targets) error {
	var obj map[string]raw
	if err := json.Unmarshal(data, &obj); err != nil || obj == nil {
		return errors.New("expected object")
	}
	return assignRecord(obj, required, optional)
}

func assignRecord(obj map[string]raw, required, optional targets) error {
	var missing []string
	for key := range required {
		if _, ok := obj[key]; !ok {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return fmt.Errorf("missing %s", strings.Join(missing, ", "))
	}
	for key, value := range obj {
		dest, ok := required[key]
		if !ok {
			dest, ok = optional[key]
		}
		if !ok {
			return fmt.Errorf("unexpected field %s", key)
		}
		if p, ok := dest.(*raw); ok {
			*p = value
			continue
		}
		if string(value) == "null" || json.Unmarshal(value, dest) != nil {
			return fmt.Errorf("invalid %s", key)
		}
	}
	return nil
}

// validateReplayJSON checks the entire input before encoding/json can
// replace lone surrogates or collapse duplicate decoded keys.
func validateReplayJSON(data []byte) error {
	if !utf8.Valid(data) || !json.Valid(data) || !validSurrogates(data) {
		return errors.New("invalid UTF-8 JSON document or surrogate")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	first, err := d.Token()
	if err != nil {
		return err
	}
	return skip(d, first)
}

// ReadV6 validates the full candidate format before exposing any replay data.
// Public replay continues to use ReadJSON until the coordinated cutover.
func ReadV6(data []byte) (Report, error) {
	if len(data) > ReplayLimit {
		return Report{}, errors.New("report exceeds replay limit")
	}
	if err := validateReplayJSON(data); err != nil {
		return Report{}, err
	}
	var root map[string]raw
	if json.Unmarshal(data, &root) != nil || string(root["schemaVersion"]) != "6" {
		return Report{}, errors.New("unsupported schemaVersion: expected 6")
	}
	var r Report
	var scope raw
	var changes, groups, diagnostics, custom []raw
	if err := assignRecord(root, targets{"schemaVersion": &r.SchemaVersion, "scope": &scope, "complete": &r.Complete, "changes": &changes, "groups": &groups, "diagnostics": &diagnostics}, targets{"customChanges": &custom}); err != nil {
		return Report{}, err
	}
	if err := r.readChecks(scope); err != nil {
		return Report{}, fmt.Errorf("scope: %w", err)
	}
	if err := r.readCustom(custom); err != nil {
		return Report{}, err
	}
	if r.Complete != (len(diagnostics) == 0) {
		return Report{}, errors.New("complete conflicts with diagnostics")
	}
	type identity struct{ check, file, name, qualifier string }
	seen := map[identity]bool{}
	seenStages := map[[2]string]bool{}
	for i, item := range changes {
		c, err := r.readV6Change(item)
		if err != nil {
			return Report{}, fmt.Errorf("changes[%d]: %w", i, err)
		}
		key := identity{check: c.Check, file: c.PackageFile, name: c.DepName}
		switch c.Check {
		case workflowCheck:
		// Repeated steps are distinct occurrences.
		case imageCheck:
			if c.Stage != "" {
				stage := [2]string{c.PackageFile, c.Stage}
				if seenStages[stage] {
					return Report{}, fmt.Errorf("changes[%d]: duplicate stage %q in %q", i, c.Stage, c.PackageFile)
				}
				seenStages[stage] = true
			}
		case npmCheck:
			// A section move occupies both declaration identities.
			for _, side := range []*Declaration{c.Before, c.After} {
				if side == nil || side == c.After && c.Before != nil && c.Before.DepType == side.DepType {
					continue
				}
				key.qualifier = side.DepType
				if seen[key] {
					return Report{}, fmt.Errorf("changes[%d]: duplicate npm.dependencies entry in %s", i, side.DepType)
				}
				seen[key] = true
			}
		default:
			if c.Task != nil {
				key.qualifier = *c.Task
			}
			if seen[key] {
				return Report{}, fmt.Errorf("changes[%d]: duplicate %s change for %q in %q", i, c.Check, c.DepName, c.PackageFile)
			}
			seen[key] = true
		}
		r.Changes = append(r.Changes, c)
	}
	exclusions := make(map[exclusion]bool)
	for i, item := range diagnostics {
		issue, err := r.readV6Diagnostic(item, exclusions)
		if err != nil {
			return Report{}, fmt.Errorf("diagnostics[%d]: %w", i, err)
		}
		r.Diagnostics = append(r.Diagnostics, issue)
	}
	if err := r.checkCustomLoss(exclusions); err != nil {
		return Report{}, err
	}
	if err := r.readGroups(groups); err != nil {
		return Report{}, fmt.Errorf("groups: %w", err)
	}
	if err := r.checkExclusions(exclusions); err != nil {
		return Report{}, err
	}
	return r, nil
}

func checkName(manager, kind string) (string, error) {
	name := manager + "." + kind
	if !slices.Contains(initialChecks, name) {
		return "", fmt.Errorf("unsupported check %q", name)
	}
	return name, nil
}

func (r *Report) readChecks(scope raw) error {
	var checks []raw
	if err := decodeRecord(scope, targets{"checks": &checks}, nil); err != nil {
		return err
	}
	seen := map[string]bool{}
	r.Replay = new(ReplayScope)
	for _, item := range checks {
		var manager, kind string
		var enabled bool
		var options raw
		if err := decodeRecord(item, targets{"manager": &manager, "kind": &kind, "enabled": &enabled}, targets{"options": &options}); err != nil {
			return err
		}
		if manager == "custom" && kind == "regex" {
			if !enabled || seen[customCheck] {
				return errors.New("invalid custom check")
			}
			seen[customCheck] = true
			if err := decodeRecord(options, targets{"names": &r.Replay.CustomNames}, nil); err != nil {
				return err
			}
			if err := validateCustomNames(r.Replay.CustomNames); err != nil {
				return err
			}
			r.Replay.Enabled = append(r.Replay.Enabled, customCheck)
			continue
		}
		name, err := checkName(manager, kind)
		if err != nil {
			return err
		}
		if seen[name] {
			return fmt.Errorf("duplicate check %s", name)
		}
		seen[name] = true
		if enabled {
			r.Replay.Enabled = append(r.Replay.Enabled, name)
		} else if name == goCheck || name == npmCheck || name == toolsCheck {
			return fmt.Errorf("disabled check %s is mandatory", name)
		}
		if enabled && name == lockCheck {
			if err := decodeRecord(options, targets{"mode": &r.Replay.LockMode, "directories": &r.MiseLockDirs}, nil); err != nil {
				return fmt.Errorf("lock options: %w", err)
			}
			switch r.Replay.LockMode {
			case "expanded":
			case "fixed":
				if len(r.MiseLockDirs) > 0 {
					return errors.New("fixed lock directories must be empty")
				}
			default:
				return errors.New("invalid lock mode")
			}
		} else if options != nil {
			return fmt.Errorf("unexpected options for %s", name)
		}
	}
	for _, name := range initialChecks {
		if !seen[name] {
			return fmt.Errorf("missing check %s", name)
		}
	}
	return nil
}

// IsWorkflowPath identifies workflow files accepted by the v6 reader.
func IsWorkflowPath(file string) bool {
	ext := path.Ext(file)
	return path.Dir(file) == ".github/workflows" && (ext == ".yml" || ext == ".yaml")
}

// IsDockerfilePath excludes Dockerfile-specific ignore files.
func IsDockerfilePath(file string) bool {
	base := path.Base(file)
	return base == "Dockerfile" || strings.HasPrefix(base, "Dockerfile.") && !strings.HasSuffix(base, ".dockerignore")
}

func validPackageFile(file string) bool {
	return fs.ValidPath(file) && file != "." && !strings.ContainsAny(file, "\\\x00")
}

func (r Report) owner(manager, kind, file string) (string, error) {
	name, err := checkName(manager, kind)
	if err != nil {
		return "", err
	}
	if !slices.Contains(r.Replay.Enabled, name) {
		return "", fmt.Errorf("disabled check %s", name)
	}
	if !validPackageFile(file) {
		return "", errors.New("invalid packageFile")
	}
	base := path.Base(file)
	var valid bool
	switch name {
	case goCheck:
		valid = base == "go.mod"
	case npmCheck:
		valid = base == "package.json"
	case workflowCheck:
		valid = IsWorkflowPath(file)
	case imageCheck:
		valid = IsDockerfilePath(file)
	case lockCheck:
		valid = true // Group and diagnostic paths depend on lock selection.
	default:
		valid = base == "mise.toml" || base == ".mise.toml" || file == groupedConfig
	}
	if !valid {
		return "", fmt.Errorf("invalid packageFile for %s", name)
	}
	return name, nil
}
