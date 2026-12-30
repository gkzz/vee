package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"unicode"
)

// MisePair identifies one affected lockfile in a saved v3 report.
type MisePair struct {
	ConfigPaths []string     `json:"configPaths"`
	LockPath    string       `json:"lockPath"`
	Status      string       `json:"status"`
	Updates     []PairUpdate `json:"updates"`
}

type PairUpdate struct {
	Name      string       `json:"name"`
	Requested PairVersions `json:"requested"`
	Locked    PairVersions `json:"locked"`
}

type PairVersions struct {
	Before  string `json:"before"`
	After   string `json:"after"`
	Changed bool   `json:"changed"`
}

func readPair(d *json.Decoder, first json.Token, p *MisePair) error {
	return object(d, first, fields{
		"configPaths": array(d, &p.ConfigPaths, func(_ *json.Decoder, v json.Token, path *string) error {
			return textField(path)(v)
		}),
		"lockPath": textField(&p.LockPath),
		"status":   textField(&p.Status),
		"updates":  array(d, &p.Updates, readPairUpdate),
	})
}

func readPairUpdate(d *json.Decoder, first json.Token, u *PairUpdate) error {
	if err := object(d, first, fields{
		"name":      textField(&u.Name),
		"requested": pairVersions(d, &u.Requested),
		"locked":    pairVersions(d, &u.Locked),
	}); err != nil {
		return err
	}
	if !u.Requested.Changed && !u.Locked.Changed {
		return errors.New("unchanged mise tool update")
	}
	return nil
}

func pairVersions(d *json.Decoder, dest *PairVersions) field {
	return func(first json.Token) error {
		if err := object(d, first, fields{
			"before":  textField(&dest.Before),
			"after":   textField(&dest.After),
			"changed": boolField(&dest.Changed),
		}); err != nil {
			return err
		}
		if dest.Changed != (dest.Before != dest.After) {
			return errors.New("inconsistent changed flag")
		}
		return nil
	}
}

// ValidMiseLockDir accepts a canonical repository-relative directory path.
func ValidMiseLockDir(path string) bool {
	if path == "." || path == "" || strings.HasPrefix(path, "-") || strings.ContainsAny(path, "\\:") || strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return false
	}
	return fs.ValidPath(path)
}

func selectedConfigPaths(dir string) []string {
	return []string{dir + "/.mise.toml", dir + "/mise.toml"}
}

func containsSorted(values []string, value string) bool {
	_, found := slices.BinarySearch(values, value)
	return found
}

func (p MisePair) validPaths(dirs []string, explicit bool) bool {
	var allowed []string
	switch p.LockPath {
	case ".config/mise/mise.lock":
		allowed = []string{groupedConfig}
		if explicit && containsSorted(dirs, ".config/mise") {
			allowed = append(allowed, selectedConfigPaths(".config/mise")...)
		}
	case "mise.lock":
		allowed = []string{".mise.toml", "mise.toml"}
	default:
		if !explicit || !strings.HasSuffix(p.LockPath, "/mise.lock") {
			return false
		}
		dir := strings.TrimSuffix(p.LockPath, "/mise.lock")
		if !containsSorted(dirs, dir) {
			return false
		}
		allowed = selectedConfigPaths(dir)
	}
	for i, path := range p.ConfigPaths {
		if !slices.Contains(allowed, path) || i > 0 && path <= p.ConfigPaths[i-1] {
			return false
		}
	}
	return len(p.ConfigPaths) == 1 || p.Status == "incomplete" && len(p.Updates) == 0
}

// Decode only after checking schemaVersion. Earlier schemas ignore misePairs.
func (r *Report) readMisePairs(data []byte, explicit bool) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	first, err := d.Token()
	if err != nil {
		return err
	}
	rootFields := fields{"misePairs": array(d, &r.MisePairs, readPair)}
	if explicit {
		rootFields["miseLockDirs"] = array(d, &r.MiseLockDirs, func(_ *json.Decoder, v json.Token, path *string) error {
			return textField(path)(v)
		})
	}
	if err := object(d, first, rootFields, "miseLock"); err != nil {
		return err
	}
	return r.validatePairs(explicit)
}

func (r Report) validatePairs(explicit bool) error {
	if explicit {
		if len(r.MiseLockDirs) == 0 {
			return errors.New("expected nonempty miseLockDirs")
		}
		for i, dir := range r.MiseLockDirs {
			if !ValidMiseLockDir(dir) || i > 0 && dir <= r.MiseLockDirs[i-1] {
				return errors.New("invalid or unordered mise lock directories")
			}
		}
	}
	// A configuration belongs to at most one validated adjacent pair.
	updatesByConfig := make(map[string][]PairUpdate)
	for i, p := range r.MisePairs {
		if i > 0 && p.LockPath <= r.MisePairs[i-1].LockPath {
			return errors.New("duplicate or unordered mise lock path")
		}
		if !p.validPaths(r.MiseLockDirs, explicit) {
			return errors.New("invalid mise pair paths")
		}
		switch p.Status {
		case "available", "incomplete":
		case "unavailable":
			if len(p.Updates) > 0 {
				return errors.New("unavailable pair has updates")
			}
		default:
			return errors.New("invalid mise pair status")
		}
		for j, u := range p.Updates {
			if j > 0 && u.Name <= p.Updates[j-1].Name {
				return errors.New("duplicate or unordered mise tool update")
			}
		}
		if len(p.Updates) > 0 {
			updatesByConfig[p.ConfigPaths[0]] = p.Updates
		}
	}
	for _, c := range r.Changes {
		if c.Manager == "mise" && c.DisplayType() == "tools" {
			if _, found := slices.BinarySearchFunc(updatesByConfig[c.PackageFile], c.DepName, compareToolName); found {
				return errors.New("grouped mise tool also in changes")
			}
		}
	}
	return r.checkPairDiagnostics()
}

func compareToolName(u PairUpdate, name string) int {
	return strings.Compare(u.Name, name)
}

func (r Report) checkPairDiagnostics() error {
	// A lock path and its configuration paths identify at most one pair.
	incomplete := map[string]string{}
	if r.MiseLock != nil && r.MiseLock.Status == "incomplete" {
		incomplete[r.MiseLock.Path] = r.MiseLock.Path
		incomplete[groupedConfig] = r.MiseLock.Path
	}
	for _, p := range r.MisePairs {
		if p.Status == "incomplete" {
			incomplete[p.LockPath] = p.LockPath
			for _, path := range p.ConfigPaths {
				incomplete[path] = p.LockPath
			}
		}
	}
	var recordedPaths []string
	explained := map[string]bool{}
	for _, d := range r.Diagnostics {
		if r.SchemaVersion == 5 {
			switch d.Code {
			case "unsupportedMiseMinVersion":
				if !r.Scope.MiseMinVersion {
					return errors.New("min_version diagnostic outside scope")
				}
			case "miseTaskToolsUnsupported":
				continue
			}
		}
		if r.SchemaVersion >= 4 && d.Code == "miseLockDirectoryMissing" {
			if !containsSorted(r.MiseLockDirs, d.PackageFile) {
				return errors.New("mise lock directory diagnostic without selected directory")
			}
			// Index only paths known to have existed in
			// at least one snapshot. An obscured path may be absent.
			if recordedPaths == nil {
				recordedPaths = make([]string, 0, len(r.MisePairs)+len(r.Changes))
				for _, pair := range r.MisePairs {
					recordedPaths = append(recordedPaths, pair.LockPath)
				}
				for _, change := range r.Changes {
					recordedPaths = append(recordedPaths, change.PackageFile)
				}
				for _, issue := range r.Diagnostics {
					if r.SchemaVersion >= 5 && issue.Code == "miseTaskToolsUnsupported" {
						recordedPaths = append(recordedPaths, issue.PackageFile)
					}
					switch issue.Code {
					case "dockerfileImageUnsupported", "workflowUnreadable", "workflowReferenceUnsupported":
						if r.SchemaVersion == 6 {
							recordedPaths = append(recordedPaths, issue.PackageFile)
						}
					case "nonRegularManifest", "ambiguousManifestMove", "moduleIdentityChanged",
						"unsupportedMiseDeclaration", "unsupportedMiseMinVersion":
						recordedPaths = append(recordedPaths, issue.PackageFile)
					}
				}
				slices.Sort(recordedPaths)
			}
			prefix := d.PackageFile + "/"
			i, _ := slices.BinarySearch(recordedPaths, prefix)
			if i < len(recordedPaths) && strings.HasPrefix(recordedPaths[i], prefix) {
				return fmt.Errorf("missing mise directory %q contains a recorded path", d.PackageFile)
			}
			continue
		}
		// min_version is compared independently of tool and lock data.
		if d.Code == "unsupportedMiseMinVersion" {
			continue
		}
		if d.Context != nil && d.Context.Check != lockCheck {
			continue
		}
		if lock, ok := incomplete[d.PackageFile]; ok {
			explained[lock] = true
		} else if d.Code == "miseLockIncomplete" {
			return errors.New("mise lock diagnostic without incomplete pair")
		}
	}
	if r.MiseLock != nil && r.MiseLock.Status == "incomplete" && !explained[r.MiseLock.Path] {
		return fmt.Errorf("missing diagnostic for %s", r.MiseLock.Path)
	}
	for _, p := range r.MisePairs {
		if p.Status == "incomplete" && !explained[p.LockPath] {
			return fmt.Errorf("missing diagnostic for %s", p.LockPath)
		}
	}
	return nil
}
