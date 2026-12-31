package staged

import (
	"context"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/gkzz/vee/internal/diff"
)

// ReadRevisionChanges compares the unique merge base with the right commit.
func ReadRevisionChanges(ctx context.Context, left, right string, options diff.Options, resolve ResolveOptions) (Changes, error) {
	return ReadRevisionChangesWithSettingsPath(ctx, left, right, options, resolve, "")
}

// ReadRevisionChangesWithSettingsPath compares the unique merge base with the
// right commit and resolves settings from the same baseline snapshot.
func ReadRevisionChangesWithSettingsPath(ctx context.Context, left, right string, options diff.Options, resolve ResolveOptions, settingsPath string) (Changes, error) {
	return compareCaptured(CaptureRevisions(ctx, left, right, options, resolve, settingsPath))
}

// CaptureRevisions prepares the merge base and right commit for either mode.
func CaptureRevisions(ctx context.Context, left, right string, options diff.Options, resolve ResolveOptions, settingsPath string) (Changes, error) {
	g, err := newGitReader(ctx, nil)
	if err != nil {
		return Changes{}, err
	}
	g.options = options
	g.resolve = resolve
	g.settingsPath = settingsPath
	a, err := g.commitID(left)
	if err != nil {
		return Changes{}, err
	}
	b := a
	if left != right {
		b, err = g.commitID(right)
		if err != nil {
			return Changes{}, err
		}
	}
	base, err := g.mergeBase(a, b)
	if err != nil {
		return Changes{}, err
	}
	before, err := g.baseline(base)
	if err != nil {
		return Changes{}, err
	}
	g.preparePlan()
	after, err := g.tree(b)
	if err != nil {
		return Changes{}, err
	}
	missingDirs := g.missingMiseDirs(before, after)
	g.retainManifestAncestors(before, after)
	g.retainManifestAncestors(after, before)
	paths := maps.Clone(before)
	maps.Copy(paths, after)
	var changed []string
	for _, name := range slices.Sorted(maps.Keys(paths)) {
		if before[name] != after[name] {
			changed = append(changed, name)
		}
	}
	return Changes{reader: g, snapshot: gitSnapshot{committed: true, missingDirs: missingDirs, head: base, before: before, after: after, changed: changed}}, nil
}

func (g gitReader) tree(id string) (map[string]entry, error) {
	raw, err := g.read("ls-tree", "--full-tree", "-r", "-z", id)
	if err != nil {
		return nil, err
	}
	return g.inventory(raw, false)
}

// Resolve exact branch names without allowing Git revision expressions or tags.
func (g gitReader) commitID(name string) (string, error) {
	var id string
	if name == "HEAD" {
		raw, err := g.read("show-ref", "--verify", "--hash", "HEAD")
		if err != nil {
			return "", fmt.Errorf("cannot resolve HEAD: %w", err)
		}
		id = strings.TrimSpace(raw)
	} else {
		local, remote := "refs/heads/"+name, "refs/remotes/"+name
		raw, err := g.read("for-each-ref", "--format=%(objectname) %(refname)", local, remote)
		if err != nil {
			return "", err
		}
		for line := range strings.SplitSeq(raw, "\n") {
			hash, ref, _ := strings.Cut(line, " ")
			if ref != local && ref != remote {
				continue
			}
			if id != "" {
				return "", fmt.Errorf("ambiguous branch %q, use a full commit ID", name)
			}
			id = hash
		}
	}
	// A full-length hex string can also be an exact branch name.
	if fullObjectID(name) {
		oid := strings.ToLower(name)
		if g.isCommit(oid) {
			if id != "" && id != oid {
				return "", fmt.Errorf("ambiguous branch and commit ID %q, rename the branch or use a different ref", name)
			}
			return oid, nil
		}
	}
	if id != "" && g.isCommit(id) {
		return id, nil
	}
	return "", fmt.Errorf("cannot resolve %q locally, use HEAD, a branch or a full commit ID", name)
}

func (g gitReader) isCommit(id string) bool {
	kind, err := g.read("cat-file", "-t", id)
	if err != nil || strings.TrimSpace(kind) != "commit" {
		return false
	}
	// A short ID or ref may resolve to a different full object name.
	resolved, err := g.read("rev-parse", "--verify", "--end-of-options", id)
	return err == nil && strings.TrimSpace(resolved) == id
}

func fullObjectID(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func (g gitReader) mergeBase(a, b string) (string, error) {
	raw, err := g.read("merge-base", "--all", a, b)
	if err != nil {
		return "", fmt.Errorf("cannot find a merge base, check that both commits share history and deepen a shallow clone: %w", err)
	}
	bases := strings.Fields(raw)
	if len(bases) != 1 {
		return "", fmt.Errorf("multiple merge bases, choose revisions with a unique merge base")
	}
	base := bases[0]
	if base == a || base == b {
		return base, nil
	}
	shallow, err := g.read("rev-parse", "--is-shallow-repository")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(shallow) == "true" {
		// A truncated side branch may hide a better common ancestor.
		roots, err := g.read("rev-list", "--max-parents=0", a, b, "^"+base)
		if err != nil {
			return "", err
		}
		for _, root := range strings.Fields(roots) {
			// rev-list hides parents at a shallow boundary. The original
			// commit header still lists them, unlike a genuine root.
			raw, err := g.read("cat-file", "commit", root)
			if err != nil {
				return "", err
			}
			header, _, _ := strings.Cut(raw, "\n\n")
			if strings.Contains(header, "\nparent ") {
				return "", fmt.Errorf("shallow history may hide another merge base, deepen the clone and retry")
			}
		}
	}
	return base, nil
}
