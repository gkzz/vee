package compare

import (
	"path"
	"slices"
	"strings"

	"github.com/gkzz/vee/internal/diff"
	"github.com/gkzz/vee/internal/report"
)

// BuildV6 uses effective comparison options, including checks with zero rows.
// It only accepts fresh comparison results, never legacy saved reports.
func BuildV6(result diff.Result) report.Report {
	r := build(result, true)
	r.SchemaVersion = 6
	r.Scope = nil
	scope := &report.ReplayScope{Enabled: BuiltInChecks(diff.Options{
		MiseMinVersion: result.MiseMinVersion, MiseTaskTools: result.MiseTaskTools,
		MiseLock: result.MiseLock != nil, MiseLockExpanded: result.MisePairs != nil,
		GitHubActions: result.GitHubActions, Dockerfile: result.Dockerfile,
	})}
	r.Replay = scope
	if r.Custom != nil {
		scope.Enabled = append(scope.Enabled, "custom.regex")
		scope.CustomNames = slices.Clone(result.CustomNames)
		slices.SortFunc(r.Custom.Changes, func(a, b report.CustomChange) int {
			if a.Path != b.Path {
				return strings.Compare(a.Path, b.Path)
			}
			return strings.Compare(a.Name, b.Name)
		})
	}
	switch {
	case result.MiseLock != nil:
		scope.LockMode = "fixed"
	case result.MisePairs != nil:
		scope.LockMode = "expanded"
	}
	for i := range r.Changes {
		c := &r.Changes[i]
		switch c.Manager {
		case "github-actions":
			c.Check = "github-actions.step"
		case "dockerfile":
			c.Check = "dockerfile.base-image"
		case "gomod":
			c.Check = "gomod.requirements"
		case "npm":
			c.Check = "npm.dependencies"
		case "mise":
			switch c.DisplayType() {
			case "taskTools":
				c.Check = "mise.task-tools"
			case "minimum":
				c.Check = "mise.minimum"
			case "tools":
				c.Check = "mise.tools"
			}
		}
	}
	// A blocked configuration can prevent lock comparison before the lock
	// reader runs. V6 requires a separate explanation for every such group.
	blocked := map[string]bool{}
	explained := map[string]bool{}
	for i := range r.Diagnostics {
		d := &r.Diagnostics[i]
		switch d.Code {
		case "miseLockIncomplete":
			explained[d.PackageFile] = true
		case "nonRegularManifest", "manifestAbsenceUnverified", "unsupportedMiseDeclaration":
			blocked[d.PackageFile] = true
		}
	}
	originalCount := len(r.Diagnostics)
	checkLock := func(lock string, configs []string, status *string) {
		if len(configs) != 1 || !blocked[configs[0]] || explained[lock] || explained[configs[0]] {
			return
		}
		if *status != "incomplete" && !slices.ContainsFunc(result.ComparisonIssues[configs[0]], func(d diff.ComparisonIssue) bool { return d.Code == "unsupportedMiseDeclaration" }) {
			return
		}
		*status = "incomplete"
		r.Diagnostics = append(r.Diagnostics, report.Diagnostic{PackageFile: lock, Code: "miseLockIncomplete", Message: "Cannot compare the lockfile because its configuration is incomplete.", Context: &report.DiagnosticContext{Check: "mise.lockfile"}})
	}
	if l := r.MiseLock; l != nil {
		checkLock(l.Path, []string{".config/mise/config.toml"}, &l.Status)
	}
	for i := range r.MisePairs {
		p := &r.MisePairs[i]
		checkLock(p.LockPath, p.ConfigPaths, &p.Status)
	}
	if len(r.Diagnostics) > originalCount {
		// Restore package path order without changing the order within a file.
		slices.SortStableFunc(r.Diagnostics, func(a, b report.Diagnostic) int { return strings.Compare(a.PackageFile, b.PackageFile) })
	}
	return r
}

func diagnosticOwner(file, code string, workflowEnabled bool) string {
	switch code {
	case "workflowUnreadable", "workflowReferenceUnsupported":
		return "github-actions.step"
	case "dockerfileImageUnsupported":
		return "dockerfile.base-image"
	case "miseTaskToolsUnsupported":
		return "mise.task-tools"
	case "unsupportedMiseMinVersion":
		return "mise.minimum"
	case "miseLockIncomplete", "miseLockDirectoryMissing":
		return "mise.lockfile"
	}
	if report.IsWorkflowPath(file) && (!report.IsDockerfilePath(file) || workflowEnabled) {
		return "github-actions.step"
	}
	if report.IsDockerfilePath(file) {
		return "dockerfile.base-image"
	}
	switch path.Base(file) {
	case "go.mod":
		return "gomod.requirements"
	case "package.json":
		return "npm.dependencies"
	case "mise.lock":
		return "mise.lockfile"
	default:
		return "mise.tools"
	}
}

// Use the replay parser for both sides. The after side determines the
// dependency name when a named stage switches repositories.
func setImageDetails(c *report.Change) bool {
	if c.Before != nil {
		image, err := report.ParseImageReference(c.Before.Value)
		if err != nil {
			return false
		}
		c.BeforeImage = &image
		c.DepName = image.Repository
	}
	if c.After != nil {
		image, err := report.ParseImageReference(c.After.Value)
		if err != nil {
			return false
		}
		c.AfterImage = &image
		c.DepName = image.Repository
	}
	return true
}
