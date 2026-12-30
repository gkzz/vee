package diff

import (
	"github.com/gkzz/vee/internal/dockerrefs"
	"github.com/gkzz/vee/internal/workflowrefs"
)

func (o Options) IsReferencePath(name string) bool {
	return o.GitHubActions && workflowrefs.InScope(name) || o.Dockerfile && dockerrefs.InScope(name)
}

func (o Options) compareReferences(name string, before, after Inventory, read func(string) (string, error)) ([]RequirementChange, []ComparisonIssue, error) {
	var blobs [2][]byte
	for i, files := range []Inventory{before, after} {
		entry, ok := files[name]
		if !ok {
			if obscuringPath(files, name) != "" {
				return nil, []ComparisonIssue{{Code: "manifestAbsenceUnverified", Message: "cannot confirm manifest absence"}}, nil
			}
			continue
		}
		if !entry.Regular {
			return nil, []ComparisonIssue{{Code: "nonRegularManifest", Message: "not a regular file"}}, nil
		}
		raw, err := read(entry.ID)
		if err != nil {
			return nil, nil, err
		}
		blobs[i] = []byte(raw)
	}
	var rows []RequirementChange
	var issues []ComparisonIssue
	add := func(kind, dep, job, stage, old, next string) {
		row := RequirementChange{Path: name, Module: dep, JobID: job, Stage: stage, Before: old, After: next}
		if old != "" {
			row.BeforeType = kind
		}
		if next != "" {
			row.AfterType = kind
		}
		rows = append(rows, row)
	}
	if o.GitHubActions && workflowrefs.InScope(name) {
		changes, gaps := workflowrefs.CompareDetailed(name, blobs[0], blobs[1])
		for _, c := range changes {
			add("step", c.Action, c.Job, "", c.Before, c.After)
		}
		for _, gap := range gaps {
			if gap.Unreadable {
				issues = append(issues, ComparisonIssue{Code: "workflowUnreadable", Message: "Cannot read workflow steps."})
			} else {
				issues = append(issues, ComparisonIssue{Code: "workflowReferenceUnsupported", Message: "Cannot compare a workflow step reference.", JobID: gap.Job})
			}
		}
	}
	if o.Dockerfile && dockerrefs.InScope(name) {
		changes, gaps := dockerrefs.CompareDetailed(name, blobs[0], blobs[1])
		for _, c := range changes {
			add("base-image", "", "", c.Stage, c.Before, c.After)
		}
		for _, gap := range gaps {
			issues = append(issues, ComparisonIssue{Code: "dockerfileImageUnsupported", Message: "Cannot compare a Dockerfile base image.", Stage: gap.Stage})
		}
	}
	return rows, issues, nil
}
