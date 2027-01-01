package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

type record map[string]any

func checkFields(check string) record {
	manager, kind, _ := strings.Cut(check, ".")
	return record{"manager": manager, "kind": kind}
}

func nonNil[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}

func (r Report) v6Checks() ([]record, error) {
	if r.SchemaVersion != 6 || r.Replay == nil || r.Scope != nil {
		return nil, errors.New("expected a v6 report with explicit scope")
	}
	enabled := map[string]bool{}
	for _, check := range r.Replay.Enabled {
		if enabled[check] || check != customCheck && !slices.Contains(initialChecks, check) {
			return nil, fmt.Errorf("duplicate or unsupported check %q", check)
		}
		enabled[check] = true
	}
	if !enabled[lockCheck] && (r.Replay.LockMode != "" || len(r.MiseLockDirs) > 0) {
		return nil, errors.New("lock options without enabled check")
	}
	if (r.MiseLock != nil) != (r.Replay.LockMode == "fixed") || r.MisePairs != nil && r.Replay.LockMode != "expanded" {
		return nil, errors.New("lock groups conflict with scope")
	}
	checks := make([]record, 0, len(initialChecks))
	for _, name := range initialChecks {
		check := checkFields(name)
		check["enabled"] = enabled[name]
		if name == lockCheck && enabled[name] {
			check["options"] = record{"mode": r.Replay.LockMode, "directories": nonNil(r.MiseLockDirs)}
		}
		checks = append(checks, check)
	}
	if enabled[customCheck] != (r.Custom != nil) || enabled[customCheck] != (r.Replay.CustomNames != nil) {
		return nil, errors.New("custom results conflict with scope")
	}
	if enabled[customCheck] {
		if err := validateCustomNames(r.Replay.CustomNames); err != nil {
			return nil, err
		}
		checks = append(checks, record{"manager": "custom", "kind": "regex", "enabled": true, "options": record{"names": r.Replay.CustomNames}})
	}
	return checks, nil
}

func v6Side(d *Declaration, image *ImageReference) record {
	if d == nil {
		return nil
	}
	side := record{"value": d.Value}
	switch d.DepType {
	case "require", "indirect", "dependencies", "devDependencies":
		side["details"] = record{"depType": d.DepType}
	case "base-image":
		if image != nil {
			fields := record{"repository": image.Repository}
			for key, value := range map[string]string{"registry": image.Registry, "port": image.Port, "tag": image.Tag, "digest": image.Digest} {
				if value != "" {
					fields[key] = value
				}
			}
			side["details"] = fields
		}
	}
	return side
}

func (c Change) v6Record() (record, error) {
	row := checkFields(c.Check)
	if row["manager"] != c.Manager || !utf8.ValidString(c.Stage) || !utf8.ValidString(c.JobID) {
		return nil, errors.New("invalid change identity")
	}
	row["packageFile"], row["depName"] = c.PackageFile, c.DepName
	row["changeType"], row["versionChange"] = c.ChangeType, c.VersionChange
	row["before"], row["after"] = v6Side(c.Before, c.BeforeImage), v6Side(c.After, c.AfterImage)
	switch c.Check {
	case taskCheck:
		row["details"] = record{"task": c.Task}
	case workflowCheck:
		row["details"] = record{"jobId": c.JobID}
	case imageCheck:
		var stage *string
		if c.Stage != "" {
			stage = &c.Stage
		}
		row["details"] = record{"stage": stage}
	}
	return row, nil
}

func (d Diagnostic) v6Record() (record, error) {
	ctx := d.Context
	if ctx == nil {
		return nil, errors.New("missing diagnostic owner")
	}
	if !utf8.ValidString(d.Code) || !utf8.ValidString(d.Message) || !utf8.ValidString(ctx.Stage) || !utf8.ValidString(ctx.JobID) ||
		ctx.Task != nil && !utf8.ValidString(*ctx.Task) || ctx.DepName != nil && !utf8.ValidString(*ctx.DepName) {
		return nil, errors.New("invalid UTF-8 in diagnostic")
	}
	if ctx.Check == customCheck {
		return d.customRecord()
	}
	item := checkFields(ctx.Check)
	item["packageFile"], item["code"], item["message"] = d.PackageFile, d.Code, d.Message
	details := record{}
	if ctx.Task != nil {
		details["task"] = ctx.Task
	}
	if ctx.DepName != nil {
		details["depName"] = ctx.DepName
	}
	if ctx.JobID != "" {
		details["jobId"] = ctx.JobID
	}
	if ctx.Stage != "" {
		details["stage"] = ctx.Stage
	}
	if len(details) > 0 {
		item["details"] = details
	}
	return item, nil
}

func lockGroup(file, status string, configs []string, updates any) record {
	group := checkFields(lockCheck)
	group["packageFile"], group["status"] = file, status
	group["details"] = record{"configPaths": nonNil(configs)}
	group["updates"] = updates
	return group
}

// JSONV6 encodes an internal report without changing the public writer.
// Keep output private until the replay reader accepts the entire document.
func (r Report) JSONV6() (string, error) {
	return r.jsonV6(ReplayLimit)
}

func (r Report) jsonV6(limit int) (string, error) {
	if r.Custom != nil && r.Replay == nil {
		return "", ErrCustomJSON
	}
	checks, err := r.v6Checks()
	if err != nil {
		return "", err
	}
	if err := r.ValidateEncoding(); err != nil {
		return "", err
	}
	var buf bytes.Buffer
	limitError := fmt.Errorf("JSON v6 report exceeds the %d MiB replay limit", ReplayLimit>>20)
	// Encode one record at a time to bound memory for repeated long task keys.
	put := func(v any) error {
		data, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if buf.Len()+len(data) > limit {
			return limitError
		}
		buf.Write(data)
		return nil
	}
	fmt.Fprintf(&buf, `{"schemaVersion":6,"complete":%t,"scope":{"checks":`, r.Complete)
	if err := put(checks); err != nil {
		return "", err
	}
	buf.WriteString(`},"changes":[`)
	for i, c := range r.Changes {
		if i > 0 {
			buf.WriteByte(',')
		}
		item, err := c.v6Record()
		if err != nil {
			return "", err
		}
		if err := put(item); err != nil {
			return "", err
		}
	}
	if r.Custom != nil {
		buf.WriteString(`],"customChanges":[`)
		for i, c := range r.Custom.Changes {
			if i > 0 {
				buf.WriteByte(',')
			}
			row, err := customRecord(c)
			if err != nil {
				return "", err
			}
			if err := put(row); err != nil {
				return "", err
			}
		}
	}
	buf.WriteString(`],"groups":[`)
	if l := r.MiseLock; l != nil {
		if err := put(lockGroup(l.Path, l.Status, []string{groupedConfig}, nonNil(l.Updates))); err != nil {
			return "", err
		}
	}
	for i, p := range r.MisePairs {
		if i > 0 {
			buf.WriteByte(',')
		}
		if err := put(lockGroup(p.LockPath, p.Status, p.ConfigPaths, nonNil(p.Updates))); err != nil {
			return "", err
		}
	}
	buf.WriteString(`],"diagnostics":[`)
	for i, d := range r.Diagnostics {
		if i > 0 {
			buf.WriteByte(',')
		}
		item, err := d.v6Record()
		if err != nil {
			return "", err
		}
		if err := put(item); err != nil {
			return "", err
		}
	}
	buf.WriteString("]}\n")
	// Include array separators, closing delimiters and the final newline.
	if buf.Len() > limit {
		return "", limitError
	}
	replayed, err := ReadV6(buf.Bytes())
	if err != nil {
		return "", fmt.Errorf("invalid v6 report: %w", err)
	}
	// Several checks imply the declaration type rather than writing it.
	// Reject metadata that the wire representation would silently discard.
	for i, original := range r.Changes {
		decoded := replayed.Changes[i]
		if !sameField(original.Before, decoded.Before) || !sameField(original.After, decoded.After) ||
			!sameField(original.Task, decoded.Task) || original.JobID != decoded.JobID || original.Stage != decoded.Stage ||
			!sameField(original.BeforeImage, decoded.BeforeImage) || !sameField(original.AfterImage, decoded.AfterImage) {
			return "", fmt.Errorf("changes[%d]: fields conflict with %s", i, original.Check)
		}
	}
	return buf.String(), nil
}

func sameField[T comparable](a, b *T) bool {
	return a == b || a != nil && b != nil && *a == *b
}
