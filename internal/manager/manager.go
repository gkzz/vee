// Package manager builds the independent checks for a single comparison.
// See docs/specs/internal/manager/README.md for the package contract.
package manager

import (
	"cmp"
	"slices"

	"github.com/gkzz/vee/internal/custommanager"
)

// Settings holds effective check flags after baseline resolution.
type Settings struct {
	Custom                    []custommanager.Manager
	GitHubActions, Dockerfile bool
}

// Checks is immutable after construction. Its zero value selects no paths.
type Checks struct {
	custom []custommanager.Manager
	list   []check
}

type role uint8

const (
	ignore role = iota
	direct
	support
)

type check struct {
	manager, kind string
	selectPath    func(string) role
	evaluate      func(string, []byte, []byte) ([]Change, []Issue)
}

// Selection distinguishes checks to run from supporting inputs to capture.
type Selection struct {
	Custom     []custommanager.Manager
	direct     []check
	supporting bool
}

// Change describes an observed edit and the check that produced it.
type Change struct {
	Manager, Kind, Module, JobID, Stage, Before, After string
}

// Issue identifies a comparison gap and its owner.
type Issue struct {
	Manager, Kind, Code, Message, JobID, Stage string
}

// NewChecks registers each enabled implementation once, without global state.
func NewChecks(settings Settings) Checks {
	var checks Checks
	checks.custom = slices.Clone(settings.Custom)
	slices.SortFunc(checks.custom, func(a, b custommanager.Manager) int { return cmp.Compare(a.Name, b.Name) })
	if settings.GitHubActions {
		checks.list = append(checks.list, workflowCheck())
	}
	if settings.Dockerfile {
		checks.list = append(checks.list, dockerfileCheck())
	}
	return checks
}

// Select applies every check to a repository-relative Git path.
func (c Checks) Select(path string) Selection {
	var selected Selection
	for _, m := range c.custom {
		if m.Matches(path) {
			selected.Custom = append(selected.Custom, m)
		}
	}
	for _, check := range c.list {
		switch check.selectPath(path) {
		case direct:
			selected.direct = append(selected.direct, check)
		case support:
			selected.supporting = true
		}
	}
	// Order only the selected checks, leaving each parser's output intact.
	slices.SortFunc(selected.direct, func(a, b check) int {
		return cmp.Or(cmp.Compare(a.manager, b.manager), cmp.Compare(a.kind, b.kind))
	})
	return selected
}

func (s Selection) Direct() bool     { return len(s.direct) != 0 }
func (s Selection) Supporting() bool { return s.supporting }

// Evaluate shares read-only snapshots across checks. Nil means absent.
func (s Selection) Evaluate(path string, before, after []byte) ([]Change, []Issue) {
	var changes []Change
	var issues []Issue
	for _, check := range s.direct {
		rows, gaps := check.evaluate(path, before, after)
		for i := range rows {
			rows[i].Manager, rows[i].Kind = check.manager, check.kind
		}
		for i := range gaps {
			gaps[i].Manager, gaps[i].Kind = check.manager, check.kind
		}
		changes = append(changes, rows...)
		issues = append(issues, gaps...)
	}
	return changes, issues
}

// DirectChecks returns the identifiers of the checks that evaluate this path.
func (s Selection) DirectChecks() []string {
	var names []string
	for _, c := range s.direct {
		names = append(names, c.manager+"."+c.kind)
	}
	return names
}
