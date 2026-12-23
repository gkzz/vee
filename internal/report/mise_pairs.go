package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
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

func (p MisePair) validPaths() bool {
	var allowed []string
	switch p.LockPath {
	case ".config/mise/mise.lock":
		allowed = []string{groupedConfig}
	case "mise.lock":
		allowed = []string{".mise.toml", "mise.toml"}
	default:
		return false
	}
	for i, path := range p.ConfigPaths {
		if !slices.Contains(allowed, path) || i > 0 && path <= p.ConfigPaths[i-1] {
			return false
		}
	}
	return len(p.ConfigPaths) == 1 || p.Status == "incomplete" && len(p.Updates) == 0
}

// Decode only after checking schemaVersion. Earlier schemas ignore misePairs.
func (r *Report) readMisePairs(data []byte) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	first, err := d.Token()
	if err != nil {
		return err
	}
	if err := object(d, first, fields{"misePairs": array(d, &r.MisePairs, readPair)}, "miseLock"); err != nil {
		return err
	}
	for i, p := range r.MisePairs {
		if i > 0 && p.LockPath <= r.MisePairs[i-1].LockPath {
			return errors.New("duplicate or unordered mise lock path")
		}
		if !p.validPaths() {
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
		for _, c := range r.Changes {
			if c.Manager == "mise" && c.DisplayType() == "tools" && slices.Contains(p.ConfigPaths, c.PackageFile) {
				if _, found := slices.BinarySearchFunc(p.Updates, c.DepName, compareToolName); found {
					return errors.New("grouped mise tool also in changes")
				}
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
	for _, p := range r.MisePairs {
		if p.Status == "incomplete" {
			incomplete[p.LockPath] = p.LockPath
			for _, path := range p.ConfigPaths {
				incomplete[path] = p.LockPath
			}
		}
	}
	explained := map[string]bool{}
	for _, d := range r.Diagnostics {
		// min_version is compared independently of tool and lock data.
		if d.Code == "unsupportedMiseMinVersion" {
			continue
		}
		if lock, ok := incomplete[d.PackageFile]; ok {
			explained[lock] = true
		} else if d.Code == "miseLockIncomplete" {
			return errors.New("mise lock diagnostic without incomplete pair")
		}
	}
	for _, p := range r.MisePairs {
		if p.Status == "incomplete" && !explained[p.LockPath] {
			return fmt.Errorf("missing diagnostic for %s", p.LockPath)
		}
	}
	return nil
}
