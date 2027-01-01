package report

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"
)

const customCheck = "custom.regex"
const customMessage = "Cannot compare custom versions."

// Every baseline manager needs at least the name and two patterns in
// the 1 MiB settings blob. A 32-byte floor underestimates their JSON keys.
const customSettingsBytes = 1 << 20

func validateCustomNames(names []string) error {
	remaining := customSettingsBytes
	if len(names) == 0 || len(names) > customSettingsBytes/32 {
		return errors.New("invalid custom manager count")
	}
	for i, name := range names {
		remaining -= len(name)
		if name == "" || !utf8.ValidString(name) || remaining < 0 || i > 0 && names[i-1] >= name {
			return errors.New("invalid custom manager names")
		}
	}
	return nil
}

func compareCustom(a, b CustomChange) int {
	return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Name, b.Name))
}

func (r *Report) readCustom(items []raw) error {
	if (items != nil) != (r.Replay.CustomNames != nil) {
		return errors.New("customChanges conflicts with scope")
	}
	if items == nil {
		return nil
	}
	results, err := decodeValidatedCustomRecords(items)
	if err != nil {
		return err
	}
	if !slices.IsSortedFunc(results.Changes, compareCustom) {
		return errors.New("unordered customChanges")
	}
	for _, c := range results.Changes {
		if _, ok := slices.BinarySearch(r.Replay.CustomNames, c.Name); !ok {
			return errors.New("unknown custom manager")
		}
	}
	r.Custom = results
	return nil
}

var customReasons = map[string]string{
	"invalidCapture":    "empty or unmatched version capture",
	"matchLimit":        "match limit exceeded",
	"inputLimit":        "input limit exceeded",
	"nonRegularFile":    "not a regular file",
	"uncertainAbsence":  "cannot confirm file absence",
	"possibleMatchLoss": "possible match loss",
}

func (d Diagnostic) customRecord() (record, error) {
	ctx := d.Context
	for key, text := range customReasons {
		if text == ctx.CustomReason && utf8.ValidString(ctx.CustomName) && ctx.Task == nil && ctx.DepName == nil && ctx.JobID == "" && ctx.Stage == "" {
			return record{"manager": "custom", "kind": "regex", "packageFile": d.PackageFile, "code": d.Code, "message": customMessage, "details": record{"name": ctx.CustomName, "reason": key}}, nil
		}
	}
	return nil, errors.New("invalid custom diagnostic")
}

func (r Report) customDiagnostic(d Diagnostic, details raw, blocked map[exclusion]bool) (Diagnostic, error) {
	var name, reason string
	if err := decodeRecord(details, targets{"name": &name, "reason": &reason}, nil); err != nil {
		return d, errors.New("invalid custom diagnostic details")
	}
	_, listed := slices.BinarySearch(r.Replay.CustomNames, name)
	key := exclusion{file: d.PackageFile, check: customCheck, identity: name}
	text, known := customReasons[reason]
	if !listed || !known || blocked[key] || !validPackageFile(d.PackageFile) || d.Message != customMessage || d.Code != "customManagerIncomplete" {
		return d, errors.New("invalid custom diagnostic")
	}
	blocked[key] = true
	i, found := slices.BinarySearchFunc(r.Custom.Changes, CustomChange{Path: d.PackageFile, Name: name}, compareCustom)
	if found != (reason == "possibleMatchLoss") {
		return d, errors.New("custom diagnostic conflicts with results")
	}
	if found && !lostMatches(r.Custom.Changes[i]) {
		return d, errors.New("expected fewer custom matches")
	}
	d.Context = &DiagnosticContext{Check: customCheck, CustomName: name, CustomReason: text}
	d.Message = fmt.Sprintf("custom manager %q: %s", name, text)
	return d, nil
}

func lostMatches(c CustomChange) bool {
	delta := 0
	for _, n := range c.Before {
		delta += n
	}
	for _, n := range c.After {
		delta -= n
	}
	return delta > 0
}

// An empty after side may mean the file was deleted. A remaining match
// proves the file still exists, so any loss needs its own diagnostic.
func (r Report) checkCustomLoss(blocked map[exclusion]bool) error {
	if r.Custom == nil {
		return nil
	}
	for _, c := range r.Custom.Changes {
		if len(c.After) > 0 && lostMatches(c) && !blocked[exclusion{file: c.Path, check: customCheck, identity: c.Name}] {
			return errors.New("missing possible match loss diagnostic")
		}
	}
	return nil
}
