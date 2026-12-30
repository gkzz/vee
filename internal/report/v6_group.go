package report

import (
	"errors"
	"fmt"
	"slices"
)

func (r *Report) readGroups(items []raw) error {
	fixed := r.Replay.LockMode == "fixed"
	if fixed && len(items) != 1 {
		return errors.New("fixed mode requires one group")
	}
	for i, item := range items {
		var manager, kind string
		var p MisePair
		var details raw
		var updates []raw
		if err := decodeRecord(item, targets{"manager": &manager, "kind": &kind, "packageFile": &p.LockPath, "status": &p.Status, "details": &details, "updates": &updates}, nil); err != nil {
			return err
		}
		name, err := r.owner(manager, kind, p.LockPath)
		if err != nil {
			return err
		}
		if name != lockCheck {
			return fmt.Errorf("invalid group owner %s", name)
		}
		if err := decodeRecord(details, targets{"configPaths": &p.ConfigPaths}, nil); err != nil {
			return err
		}
		if fixed {
			if !slices.Equal(p.ConfigPaths, []string{groupedConfig}) {
				return errors.New("invalid fixed configPaths")
			}
			lock := MiseLock{Path: p.LockPath, Status: p.Status}
			for j, data := range updates {
				var u ToolUpdate
				if err := decodeRecord(data, targets{"name": &u.Name, "requestedBefore": &u.RequestedBefore, "requestedAfter": &u.RequestedAfter, "lockedBefore": &u.LockedBefore, "lockedAfter": &u.LockedAfter, "versionChange": &u.VersionChange}, nil); err != nil {
					return err
				}
				if err := u.validateRequest(); err != nil {
					return err
				}
				if j > 0 && u.Name <= lock.Updates[j-1].Name {
					return errors.New("unordered fixed tool updates")
				}
				lock.Updates = append(lock.Updates, u)
			}
			if err := r.setFixedLock(lock); err != nil {
				return err
			}
			continue
		}
		for j, data := range updates {
			var u PairUpdate
			var requested, locked raw
			if err := decodeRecord(data, targets{"name": &u.Name, "requested": &requested, "locked": &locked}, nil); err != nil {
				return err
			}
			if err := readVersions(requested, &u.Requested); err != nil {
				return fmt.Errorf("[%d].updates[%d].requested: %w", i, j, err)
			}
			if err := readVersions(locked, &u.Locked); err != nil {
				return fmt.Errorf("[%d].updates[%d].locked: %w", i, j, err)
			}
			if !u.Requested.Changed && !u.Locked.Changed {
				return errors.New("unchanged mise tool update")
			}
			p.Updates = append(p.Updates, u)
		}
		r.MisePairs = append(r.MisePairs, p)
	}
	return r.validatePairs(len(r.MiseLockDirs) > 0)
}

func readVersions(data raw, v *PairVersions) error {
	if err := decodeRecord(data, targets{"before": &v.Before, "after": &v.After, "changed": &v.Changed}, nil); err != nil {
		return err
	}
	if v.Changed != (v.Before != v.After) {
		return errors.New("inconsistent changed flag")
	}
	return nil
}
