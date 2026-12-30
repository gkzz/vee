package diff

import (
	"path"

	"github.com/gkzz/vee/internal/dockerrefs"
	"github.com/gkzz/vee/internal/workflowrefs"
)

type pathChecks struct {
	manifest, workflow, dockerfile, support bool
}

// NeedsSnapshotPath includes supporting files even when they have no standalone check.
func (o Options) NeedsSnapshotPath(name string) bool {
	return o.checksFor(name) != (pathChecks{})
}

func (o Options) checksFor(name string) pathChecks {
	base := path.Base(name)
	return pathChecks{
		manifest:   base == "go.mod" || base == "package.json" || IsMisePath(name),
		workflow:   o.GitHubActions && workflowrefs.InScope(name),
		dockerfile: o.Dockerfile && dockerrefs.InScope(name),
		support:    base == "go.work" || o.IsMiseLockPath(name),
	}
}
