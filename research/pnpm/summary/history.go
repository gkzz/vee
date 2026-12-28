package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/gkzz/vee/research/pnpm/summary/internal/graph"
)

type historyEntry struct {
	Commit  string          `json:"commit"`
	Subject string          `json:"subject"`
	Changes []historyChange `json:"changes"`
}

type historyChange struct {
	Name     string `json:"name,omitempty"`
	Selector string `json:"selector,omitempty"`
	Before   any    `json:"before"`
	After    any    `json:"after"`
}

type historyReport struct {
	Entries    []historyEntry    `json:"entries"`
	Gaps       []string          `json:"gaps"`
	Boundaries []historyBoundary `json:"boundaries"`
}

type historyBoundary struct {
	Commit string `json:"commit"`
	Reason string `json:"reason"`
}

// history reports lockfile changes in the first-parent history ending at sha.
// It returns a report with a gap when graph data is incomplete, matching the
// private trial's behavior while keeping individual bad commits isolated.
func history(ctx context.Context, repo, sha string, current *graph.Result) historyReport {
	report := historyReport{
		Entries: []historyEntry{}, Gaps: []string{}, Boundaries: []historyBoundary{},
	}
	unavailable := historyReport{Entries: []historyEntry{}, Boundaries: []historyBoundary{}, Gaps: []string{"history unavailable or incomplete graph"}}
	if current == nil || current.Partial {
		return unavailable
	}
	shallow, err := git(ctx, repo, 128, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return unavailable
	}
	if strings.TrimSpace(string(shallow)) == "true" {
		report.Gaps = append(report.Gaps, "shallow history")
	}
	rawCommits, err := git(ctx, repo, 4096, "rev-list", "--first-parent", "-n", "21", sha, "--", "pnpm-lock.yaml")
	if err != nil {
		return unavailable
	}
	commits := strings.Fields(string(rawCommits))
	if len(commits) > 20 {
		report.Gaps = append(report.Gaps, "20 commit limit")
	}

	for i, commit := range commits {
		if i >= 20 {
			break
		}
		headers, err := git(ctx, repo, 16<<20, "cat-file", "commit", commit)
		if err != nil {
			report.Gaps = append(report.Gaps, commit+": cannot read commit")
			continue
		}
		parts := bytes.SplitN(headers, []byte("\n\n"), 2)
		hasParent := false
		if len(parts) > 0 {
			for _, line := range bytes.Split(parts[0], []byte("\n")) {
				if bytes.HasPrefix(line, []byte("parent ")) {
					hasParent = true
					break
				}
			}
		}
		if !hasParent {
			report.Boundaries = append(report.Boundaries, historyBoundary{Commit: commit, Reason: "root commit"})
			continue
		}
		parent := commit + "^1"
		before, err := historySnapshot(ctx, repo, parent)
		if errors.Is(err, errMissingSnapshot) {
			report.Boundaries = append(report.Boundaries, historyBoundary{Commit: commit, Reason: "lockfile added"})
			continue
		}
		if err != nil {
			report.Gaps = append(report.Gaps, commit+": "+err.Error())
			continue
		}
		after, err := historySnapshot(ctx, repo, commit)
		if err != nil {
			report.Gaps = append(report.Gaps, commit+": "+err.Error())
			continue
		}
		changes := make([]historyChange, 0)
		for _, name := range current.Names {
			oldVersions := before.Versions[name]
			newVersions := after.Versions[name]
			if !slices.Equal(oldVersions, newVersions) {
				changes = append(changes, historyChange{Name: name, Before: append([]string{}, oldVersions...), After: append([]string{}, newVersions...)})
			}
		}
		selectors := append([]string{}, before.OverrideKeys...)
		seen := make(map[string]bool, len(selectors))
		for _, key := range selectors {
			seen[key] = true
		}
		for _, key := range after.OverrideKeys {
			if !seen[key] {
				selectors = append(selectors, key)
				seen[key] = true
			}
		}
		for _, selector := range selectors {
			oldValue, newValue := before.Overrides[selector], after.Overrides[selector]
			if !reflect.DeepEqual(oldValue, newValue) {
				changes = append(changes, historyChange{Selector: selector, Before: oldValue, After: newValue})
			}
		}
		if len(changes) == 0 {
			continue
		}
		subject, err := git(ctx, repo, 16<<20, "show", "-s", "--format=%s", commit)
		if err != nil {
			report.Gaps = append(report.Gaps, commit+": cannot read commit")
			continue
		}
		report.Entries = append(report.Entries, historyEntry{
			Commit: commit, Subject: strings.TrimSpace(string(subject)), Changes: changes,
		})
	}
	return report
}

func parsePrivate(data []byte) (*graph.Result, error) {
	return graph.Parse(data, graph.Options{CountDocumentRoot: true, KeepInvalidImporter: true})
}

var errMissingSnapshot = errors.New("missing snapshot")

func historySnapshot(ctx context.Context, repo, rev string) (*graph.Result, error) {
	entry, err := git(ctx, repo, 256, "ls-tree", rev, "--", "pnpm-lock.yaml")
	if err != nil {
		if strings.HasSuffix(rev, "^1") {
			if _, resolveErr := git(ctx, repo, 128, "rev-parse", "--verify", rev); resolveErr != nil {
				return nil, errors.New("missing parent")
			}
		}
		return nil, errors.New("cannot inspect snapshot")
	}
	if len(entry) == 0 {
		return nil, errMissingSnapshot
	}
	if !(bytes.HasPrefix(entry, []byte("100644 blob ")) || bytes.HasPrefix(entry, []byte("100755 blob "))) {
		return nil, fmt.Errorf("unsupported snapshot at %s", rev)
	}
	data, err := git(ctx, repo, 16<<20, "cat-file", "blob", rev+":pnpm-lock.yaml")
	if err != nil {
		return nil, fmt.Errorf("cannot read snapshot at %s", rev)
	}
	parsed, err := parsePrivate(data)
	if err != nil || parsed.Partial || parsed.InvalidOverrides {
		return nil, fmt.Errorf("unsupported snapshot at %s", rev)
	}
	return parsed, nil
}
