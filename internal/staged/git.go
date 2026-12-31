package staged

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gkzz/vee/internal/diff"
)

type gitReader struct {
	options      diff.Options
	plan         *diff.Plan
	resolve      ResolveOptions
	settingsPath string
	ctx          context.Context
	dir          string
	index        string
	budget       *readBudget
	phase        string
}

func newGitReader(ctx context.Context, budget *readBudget) (gitReader, error) {
	dir, err := os.Getwd()
	if err != nil {
		return gitReader{}, err
	}
	g := gitReader{ctx: ctx, dir: dir, budget: budget, phase: "discovery"}
	root, err := g.read("rev-parse", "--show-toplevel")
	if err != nil {
		return gitReader{}, err
	}
	g.index = os.Getenv("GIT_INDEX_FILE")
	if g.index != "" && !filepath.IsAbs(g.index) {
		// Preserve path components so the filesystem resolves symlinks and "..".
		g.index = strings.TrimSuffix(root, "\n") + string(filepath.Separator) + g.index
	}
	return g, nil
}

func (g gitReader) read(args ...string) (string, error) {
	options := []string{"--no-pager", "--no-replace-objects", "-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null"}
	ctx := g.ctx
	var cancel context.CancelCauseFunc
	if g.budget != nil {
		if err := g.check("git " + args[0]); err != nil {
			return "", err
		}
		timed, stop := context.WithDeadline(ctx, g.budget.deadline)
		defer stop()
		ctx, cancel = context.WithCancelCause(timed)
		defer cancel(nil)
	}
	cmd := exec.CommandContext(ctx, "git", append(options, args...)...)
	cmd.Dir = g.dir
	cmd.Env = append(cmd.Environ(), "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "GIT_TRACE=0", "GIT_TRACE_PACKET=0", "GIT_TRACE_PACK_ACCESS=0", "GIT_TRACE_PERFORMANCE=0", "GIT_TRACE_SETUP=0", "GIT_TRACE_SHALLOW=0", "GIT_TRACE_REFS=0", "GIT_TRACE2=0", "GIT_TRACE2_EVENT=0", "GIT_TRACE2_PERF=0")
	if g.index != "" {
		cmd.Env = append(cmd.Env, "GIT_INDEX_FILE="+g.index)
	}
	// vee uses a top-level pathspec independently of the caller's settings.
	cmd.Env = append(cmd.Env, "GIT_LITERAL_PATHSPECS=0", "GIT_GLOB_PATHSPECS=0", "GIT_NOGLOB_PATHSPECS=0", "GIT_ICASE_PATHSPECS=0")
	if g.budget != nil {
		operation := args[0]
		if operation == "cat-file" && len(args) > 1 && args[1] == "-s" {
			// Size metadata counts toward Git stdout, not manifest contents.
			operation = "cat-file -s"
		}
		return g.runBounded(ctx, cancel, cmd, operation)
	}
	output, err := cmd.Output()
	if err != nil {
		var failure *exec.ExitError
		if errors.As(err, &failure) {
			return "", fmt.Errorf("git %s: %w: %s", args[0], err, failure.Stderr)
		}
		return "", err
	}
	return string(output), nil
}

type entry struct{ mode, oid, stage string }

func (value entry) regular() bool {
	return value.mode == "100644" || value.mode == "100755"
}

type gitSnapshot struct {
	committed     bool
	head          string
	before, after map[string]entry
	changed       []string
	missingDirs   []string
}

func (g gitReader) inventory(raw string, staged bool) (map[string]entry, error) {
	entries := make(map[string]entry)
	for _, record := range strings.Split(strings.TrimSuffix(raw, "\x00"), "\x00") {
		if record == "" {
			continue
		}
		meta, name, found := strings.Cut(record, "\t")
		fields := strings.Fields(meta)
		if !found || len(fields) != 3 {
			return nil, fmt.Errorf("invalid Git inventory")
		}
		value := entry{mode: fields[0], oid: fields[2]}
		if staged {
			value.oid, value.stage = fields[1], fields[2]
			if value.stage != "0" && g.plan.NeedsSnapshotPath(name) {
				return nil, fmt.Errorf("unmerged path %q", name)
			}
		}
		entries[name] = value
	}
	return entries, nil
}

// Check directory presence before discarding unrelated tracked files.
// Revalidation includes the missing selections but not unrelated file contents.
func (g gitReader) missingMiseDirs(before, after map[string]entry) []string {
	dirs := g.plan.MiseLockDirs()
	if len(dirs) == 0 {
		return nil
	}
	missing := make(map[string]bool, len(dirs))
	for _, dir := range dirs {
		missing[dir] = true
	}
	for _, files := range []map[string]entry{before, after} {
		for name := range files {
			for i := range len(name) {
				if name[i] == '/' {
					delete(missing, name[:i])
				}
			}
			if len(missing) == 0 {
				return nil
			}
		}
	}
	return slices.Sorted(maps.Keys(missing))
}

// Keep manifests and any entries that can obscure a manifest path on the
// opposite side. Unrelated file changes are outside snapshot revalidation.
func (g gitReader) retainManifestAncestors(inventory, opposite map[string]entry) {
	ancestors := make(map[string]bool)
	for name := range opposite {
		if !g.plan.NeedsSnapshotPath(name) {
			continue
		}
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			ancestors[parent] = true
		}
	}
	maps.DeleteFunc(inventory, func(name string, _ entry) bool {
		return !g.plan.NeedsSnapshotPath(name) && !ancestors[name]
	})
}

func (g *gitReader) preparePlan() {
	if g.plan != nil {
		return
	}
	plan := diff.Prepare(g.options)
	g.plan = &plan
}

func (g *gitReader) capture() (gitSnapshot, error) {
	var snapshot gitSnapshot
	head, err := g.read("rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		var status *exec.ExitError
		if !errors.As(err, &status) {
			return snapshot, err
		}
		ref, refErr := g.read("symbolic-ref", "-q", "HEAD")
		if refErr != nil {
			if !errors.As(refErr, &status) {
				return snapshot, refErr
			}
			return snapshot, err
		}
		_, lookupErr := g.read("show-ref", "--exists", strings.TrimSpace(ref))
		if lookupErr != nil && !errors.As(lookupErr, &status) {
			return snapshot, lookupErr
		}
		if lookupErr == nil || status.ExitCode() != 2 {
			return snapshot, err
		}
		if g.resolve != nil && g.settingsPath != "" {
			return snapshot, fmt.Errorf("read %s: no HEAD baseline snapshot", g.settingsPath)
		}
	} else {
		snapshot.head = strings.TrimSpace(head)
		snapshot.before, err = g.baseline(snapshot.head)
		if err != nil {
			return snapshot, err
		}
	}
	g.preparePlan()
	index, err := g.read("ls-files", "--stage", "--full-name", "-z", ":/")
	if err != nil {
		return snapshot, err
	}
	snapshot.after, err = g.inventory(index, true)
	if err != nil {
		return snapshot, err
	}
	args := []string{"diff", "--cached", "--name-only", "-z", "--no-renames", "--no-relative", "--no-ext-diff", "--no-textconv", "--ita-invisible-in-index", "--ignore-submodules=none"}
	if snapshot.head != "" {
		args = append(args, snapshot.head)
	}
	changed, err := g.read(append(args, "--", ":/")...)
	if err != nil {
		return snapshot, err
	}
	changedPaths := strings.Split(strings.TrimSuffix(changed, "\x00"), "\x00")
	visible := make(map[string]bool)
	for _, name := range changedPaths {
		visible[name] = true
	}
	for name, value := range snapshot.after {
		if snapshot.before[name].mode == "" && !visible[name] && value.stage == "0" {
			// The cached diff hides intent-to-add entries.
			delete(snapshot.after, name)
		}
	}
	snapshot.missingDirs = g.missingMiseDirs(snapshot.before, snapshot.after)
	g.retainManifestAncestors(snapshot.before, snapshot.after)
	g.retainManifestAncestors(snapshot.after, snapshot.before)
	for _, name := range slices.Sorted(maps.Keys(snapshot.after)) {
		if snapshot.after[name].stage != "0" {
			return snapshot, fmt.Errorf("unmerged path %q", name)
		}
	}
	for _, name := range changedPaths {
		if snapshot.before[name].mode != "" || snapshot.after[name].mode != "" {
			snapshot.changed = append(snapshot.changed, name)
		}
	}
	return snapshot, nil
}

func (g gitReader) readBlob(id string) (string, error) {
	return g.read("cat-file", "blob", id)
}
