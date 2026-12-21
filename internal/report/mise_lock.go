package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type MiseLock struct {
	Path    string       `json:"path"`
	Status  string       `json:"status"`
	Updates []ToolUpdate `json:"updates"`
}

type ToolUpdate struct {
	Name            string        `json:"name"`
	RequestedBefore string        `json:"requestedBefore"`
	RequestedAfter  string        `json:"requestedAfter"`
	LockedBefore    string        `json:"lockedBefore"`
	LockedAfter     string        `json:"lockedAfter"`
	VersionChange   VersionChange `json:"versionChange"`
}

const groupedConfig = ".config/mise/config.toml"

// A v1 reader must ignore extensions even when they precede schemaVersion.
// Only decode the required lock section once the common fields establish v2.
func (r *Report) readMiseLock(data []byte) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	first, err := d.Token()
	if err != nil {
		return err
	}
	var lock MiseLock
	err = object(d, first, fields{
		"miseLock": func(v json.Token) error {
			return object(d, v, fields{
				"path":    textField(&lock.Path),
				"status":  textField(&lock.Status),
				"updates": array(d, &lock.Updates, readToolUpdate),
			})
		},
	})
	if err != nil {
		return err
	}
	if lock.Path != ".config/mise/mise.lock" {
		return errors.New("invalid mise lock path")
	}
	switch lock.Status {
	case "available":
	case "unavailable":
		if len(lock.Updates) != 0 {
			return errors.New("unavailable lock has updates")
		}
	case "incomplete":
		if r.Complete {
			return errors.New("incomplete lock in complete report")
		}
	default:
		return errors.New("invalid mise lock status")
	}
	seen := map[string]bool{}
	for _, c := range r.Changes {
		if c.PackageFile == groupedConfig && c.Manager == "mise" && c.DisplayType() == "tools" {
			seen[c.DepName] = true
		}
	}
	for _, u := range lock.Updates {
		if seen[u.Name] {
			return errors.New("duplicate mise tool update")
		}
		seen[u.Name] = true
	}
	r.MiseLock = &lock
	return nil
}

func readToolUpdate(d *json.Decoder, first json.Token, u *ToolUpdate) error {
	err := object(d, first, fields{
		"name":            textField(&u.Name),
		"requestedBefore": textField(&u.RequestedBefore),
		"requestedAfter":  textField(&u.RequestedAfter),
		"lockedBefore":    textField(&u.LockedBefore),
		"lockedAfter":     textField(&u.LockedAfter),
		"versionChange":   textField(&u.VersionChange),
	})
	if err != nil {
		return err
	}
	switch u.VersionChange {
	case VersionUnchanged:
		if u.RequestedBefore == u.RequestedAfter && u.LockedBefore != u.LockedAfter {
			return nil
		}
	case VersionUpgrade, VersionDowngrade, VersionUnknown:
		if u.RequestedBefore != u.RequestedAfter {
			return nil
		}
	}
	return errors.New("inconsistent mise tool update")
}

func lockPair(before, after string) string {
	if before == after {
		return versionText(before) + " (unchanged)"
	}
	return versionText(before) + " → " + versionText(after)
}

func (u ToolUpdate) precedes(row Change) bool {
	if row.PackageFile != groupedConfig {
		return groupedConfig < row.PackageFile
	}
	return u.Name < row.DepName
}

func (u ToolUpdate) writeText(out *strings.Builder) {
	var request string
	if u.VersionChange == VersionUnchanged {
		request = versionText(u.RequestedBefore) + " (unchanged)"
	} else {
		marker, versions := versionPair(u.RequestedBefore, u.RequestedAfter, u.VersionChange)
		request = marker + " " + versions
	}
	fmt.Fprintf(out, "  tools:%s\n    requested  %s\n    locked     %s\n",
		QuoteText(u.Name), request, lockPair(u.LockedBefore, u.LockedAfter))
}
