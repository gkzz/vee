package manager

import (
	"github.com/gkzz/vee/internal/dockerrefs"
	"github.com/gkzz/vee/internal/workflowrefs"
)

func directPaths(inScope func(string) bool) func(string) role {
	return func(path string) role {
		if inScope(path) {
			return direct
		}
		return ignore
	}
}

func workflowCheck() check {
	return check{
		manager:    "github-actions",
		kind:       "step",
		selectPath: directPaths(workflowrefs.InScope),
		evaluate:   compareWorkflow,
	}
}

func dockerfileCheck() check {
	return check{
		manager:    "dockerfile",
		kind:       "base-image",
		selectPath: directPaths(dockerrefs.InScope),
		evaluate:   compareDockerfile,
	}
}

func compareWorkflow(path string, before, after []byte) ([]Change, []Issue) {
	rows, gaps := workflowrefs.CompareDetailed(path, before, after)
	var changes []Change
	var issues []Issue
	for _, row := range rows {
		changes = append(changes, Change{Module: row.Action, JobID: row.Job, Before: row.Before, After: row.After})
	}
	for _, gap := range gaps {
		if gap.Unreadable {
			issues = append(issues, Issue{Code: "workflowUnreadable", Message: "Cannot read workflow steps."})
		} else {
			issues = append(issues, Issue{Code: "workflowReferenceUnsupported", Message: "Cannot compare a workflow step reference.", JobID: gap.Job})
		}
	}
	return changes, issues
}

func compareDockerfile(path string, before, after []byte) ([]Change, []Issue) {
	rows, gaps := dockerrefs.CompareDetailed(path, before, after)
	var changes []Change
	var issues []Issue
	for _, row := range rows {
		changes = append(changes, Change{Stage: row.Stage, Before: row.Before, After: row.After})
	}
	for _, gap := range gaps {
		issues = append(issues, Issue{Code: "dockerfileImageUnsupported", Message: "Cannot compare a Dockerfile base image.", Stage: gap.Stage})
	}
	return changes, issues
}
