package report

import (
	"errors"
	"fmt"
	"path"
)

type DiagnosticContext struct {
	CustomName, CustomReason string
	Check                    string
	Task, DepName            *string
	JobID, Stage             string
}

type exclusion struct {
	file, check, identity, tool string
	single                      bool
}

func (r Report) readV6Diagnostic(item raw, blocked map[exclusion]bool) (Diagnostic, error) {
	var d Diagnostic
	var manager, kind string
	var details raw
	if err := decodeRecord(item, targets{"manager": &manager, "kind": &kind, "packageFile": &d.PackageFile, "code": &d.Code, "message": &d.Message}, targets{"details": &details}); err != nil {
		return d, err
	}
	if d.Code == "" || d.Message == "" {
		return d, errors.New("empty diagnostic code or message")
	}
	if manager == "custom" && kind == "regex" {
		return r.customDiagnostic(d, details, blocked)
	}
	if d.Code == "customManagerIncomplete" {
		return d, errors.New("wrong custom diagnostic owner")
	}
	name, err := r.owner(manager, kind, d.PackageFile)
	if err != nil {
		return d, err
	}
	file := d.PackageFile
	ctx := &DiagnosticContext{Check: name}
	d.Context = ctx
	if name == lockCheck && d.Code != "miseLockDirectoryMissing" && !r.lockInput(file) {
		return d, errors.New("invalid lock diagnostic packageFile")
	}
	owner := name
	key := exclusion{file: file, check: name}
	switch d.Code {
	case "nonRegularManifest", "manifestAbsenceUnverified":
		if name == minCheck || name == taskCheck || name == lockCheck && path.Base(file) != "mise.lock" {
			return d, errors.New("invalid manifest diagnostic owner")
		}
		blocked[exclusion{file: file}] = true
	case "ambiguousManifestMove", "moduleIdentityChanged":
		owner = goCheck
		blocked[key] = true
	case "unsupportedMiseDeclaration":
		owner = toolsCheck
		blocked[key] = true
		blocked[exclusion{file: file, check: minCheck}] = true
	case "unsupportedMiseMinVersion":
		owner = minCheck
		blocked[key] = true
	case "miseTaskToolsUnsupported":
		owner = taskCheck
		ctx.Task = new(string)
		if err := decodeRecord(details, targets{"task": ctx.Task}, targets{"depName": &ctx.DepName}); err != nil {
			return d, fmt.Errorf("details: %w", err)
		}
		key.identity = *ctx.Task
		if ctx.DepName != nil {
			key.tool = *ctx.DepName
			key.single = true
		}
		blocked[key] = true
		details = nil
	case "miseLockDirectoryMissing", "miseLockIncomplete":
		owner = lockCheck
	case "workflowUnreadable":
		owner = workflowCheck
		blocked[key] = true
	case "workflowReferenceUnsupported":
		owner = workflowCheck
		if details != nil {
			if decodeRecord(details, targets{"jobId": &ctx.JobID}, nil) != nil || ctx.JobID == "" {
				return d, errors.New("invalid diagnostic details.jobId")
			}
			details = nil
		}
	case "dockerfileImageUnsupported":
		owner = imageCheck
		if details != nil {
			if decodeRecord(details, targets{"stage": &ctx.Stage}, nil) != nil || ctx.Stage == "" {
				return d, errors.New("invalid diagnostic details.stage")
			}
			key.identity = ctx.Stage
			blocked[key] = true
			details = nil
		}
	}
	if owner != name {
		return d, fmt.Errorf("wrong diagnostic owner for %s", d.Code)
	}
	if details != nil {
		return d, errors.New("unexpected diagnostic details")
	}
	return d, nil
}

func (r Report) lockInput(file string) bool {
	if file == groupedConfig || file == ".config/mise/mise.lock" {
		return true
	}
	if r.Replay.LockMode != "expanded" {
		return false
	}
	dir := path.Dir(file)
	if dir != "." && !containsSorted(r.MiseLockDirs, dir) {
		return false
	}
	switch path.Base(file) {
	case "mise.lock", "mise.toml", ".mise.toml":
		return true
	}
	return false
}

func (r Report) checkExclusions(blocked map[exclusion]bool) error {
	for _, c := range r.Changes {
		key := exclusion{file: c.PackageFile, check: c.Check, identity: c.Stage}
		if c.Task != nil {
			key.identity = *c.Task
		}
		single := key
		single.single = true
		single.tool = c.DepName
		if blocked[exclusion{file: c.PackageFile}] || blocked[key] || blocked[single] {
			return fmt.Errorf("excluded change in %s", c.PackageFile)
		}
	}
	validate := func(lock, status string, configs []string, count int) error {
		for _, file := range configs {
			invalid := blocked[exclusion{file: file, check: toolsCheck}]
			if invalid && status != "incomplete" {
				return errors.New("excluded configuration requires incomplete lock group")
			}
			if count > 0 && (invalid || blocked[exclusion{file: file}] || blocked[exclusion{file: lock}]) {
				return errors.New("excluded grouped update")
			}
		}
		return nil
	}
	if l := r.MiseLock; l != nil {
		return validate(l.Path, l.Status, []string{groupedConfig}, len(l.Updates))
	}
	for _, p := range r.MisePairs {
		if err := validate(p.LockPath, p.Status, p.ConfigPaths, len(p.Updates)); err != nil {
			return err
		}
	}
	return nil
}
