package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"path"
	"slices"
	"strings"
)

type gitReader struct{ ctx context.Context }

func (g gitReader) read(args ...string) (string, error) {
	options := []string{"--no-pager", "--no-replace-objects", "-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null"}
	cmd := exec.CommandContext(g.ctx, "git", append(options, args...)...)
	cmd.Env = append(cmd.Environ(), "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "GIT_TRACE=0", "GIT_TRACE_PACKET=0", "GIT_TRACE_PACK_ACCESS=0", "GIT_TRACE_PERFORMANCE=0", "GIT_TRACE_SETUP=0", "GIT_TRACE_SHALLOW=0", "GIT_TRACE_REFS=0", "GIT_TRACE2=0", "GIT_TRACE2_EVENT=0", "GIT_TRACE2_PERF=0")
	// vee uses a top-level pathspec independently of the caller's settings.
	cmd.Env = append(cmd.Env, "GIT_LITERAL_PATHSPECS=0", "GIT_GLOB_PATHSPECS=0", "GIT_NOGLOB_PATHSPECS=0", "GIT_ICASE_PATHSPECS=0")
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

type gitSnapshot struct {
	head          string
	before, after map[string]entry
	changed       string
}

func inventory(raw string, staged bool) (map[string]entry, error) {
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
		if path.Base(name) != "go.mod" && path.Base(name) != "go.work" && fields[0] != "160000" && fields[0] != "120000" {
			continue
		}
		value := entry{mode: fields[0], oid: fields[2]}
		if staged {
			value.oid, value.stage = fields[1], fields[2]
			if value.stage != "0" {
				return nil, fmt.Errorf("unmerged path %q", name)
			}
		}
		entries[name] = value
	}
	return entries, nil
}

func (g gitReader) capture() (gitSnapshot, error) {
	var snapshot gitSnapshot
	inside, err := g.read("rev-parse", "--is-inside-work-tree")
	if err != nil {
		return snapshot, err
	}
	if strings.TrimSpace(inside) != "true" {
		return snapshot, fmt.Errorf("review requires a Git worktree")
	}
	head, err := g.read("rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		ref, refErr := g.read("symbolic-ref", "-q", "HEAD")
		if refErr != nil {
			return snapshot, err
		}
		_, lookupErr := g.read("show-ref", "--exists", strings.TrimSpace(ref))
		var status *exec.ExitError
		if !errors.As(lookupErr, &status) || status.ExitCode() != 2 {
			return snapshot, err
		}
	} else {
		snapshot.head = strings.TrimSpace(head)
		tree, err := g.read("ls-tree", "--full-tree", "-r", "-z", snapshot.head)
		if err != nil {
			return snapshot, err
		}
		snapshot.before, err = inventory(tree, false)
		if err != nil {
			return snapshot, err
		}
	}
	index, err := g.read("ls-files", "--stage", "--full-name", "-z", ":/")
	if err != nil {
		return snapshot, err
	}
	snapshot.after, err = inventory(index, true)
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
	visible := make(map[string]bool)

	for _, name := range strings.Split(changed, "\x00") {
		_, before := snapshot.before[name]
		_, after := snapshot.after[name]
		if before || after {
			visible[name] = true
			snapshot.changed += name + "\x00"
		}
	}
	for name, item := range snapshot.after {
		if snapshot.before[name].mode == "" && !visible[name] {
			// A new regular index entry absent from the cached diff is intent-to-add.
			if item.mode == "100644" || item.mode == "100755" {
				delete(snapshot.after, name)
			}
		}
	}
	return snapshot, nil
}

func (snapshot gitSnapshot) indexID() string {
	var inventory strings.Builder
	for _, name := range slices.Sorted(maps.Keys(snapshot.after)) {
		item := snapshot.after[name]
		fmt.Fprintf(&inventory, "%q %s %s %s\n", name, item.mode, item.oid, item.stage)
	}
	return evidenceID([]byte(inventory.String()))
}

func (g gitReader) manifest(value entry, name string) (string, error) {
	if value.mode == "" {
		return "", nil
	}
	if value.mode != "100644" && value.mode != "100755" {
		return "", fmt.Errorf("non-regular manifest %q", name)
	}
	return g.read("cat-file", "blob", value.oid)
}
