package compare

import "github.com/gkzz/vee/internal/diff"

// BuiltInChecks lists enabled checks in report order, including those with no findings.
func BuiltInChecks(options diff.Options) []string {
	checks := []string{"gomod.requirements", "npm.dependencies", "mise.tools"}
	if options.MiseMinVersion {
		checks = append(checks, "mise.minimum")
	}
	if options.MiseTaskTools {
		checks = append(checks, "mise.task-tools")
	}
	if options.MiseLock || options.MiseLockExpanded {
		checks = append(checks, "mise.lockfile")
	}
	if options.GitHubActions {
		checks = append(checks, "github-actions.step")
	}
	if options.Dockerfile {
		checks = append(checks, "dockerfile.base-image")
	}
	return checks
}
