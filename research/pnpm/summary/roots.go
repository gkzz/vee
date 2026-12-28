package main

import (
	"bytes"
	"context"
	"path"
	"strings"

	"github.com/gkzz/vee/research/pnpm/summary/internal/graph"
)

// Only the private entry point serializes directory names and reasons.
type rootReport struct {
	Inputs, Coverage string
	Pairs            []pairReport
	Reason           string `json:",omitempty"`
	total            result
}

type pairReport struct {
	Root, Manifest, Lockfile, Coverage string
	Reason                             string `json:",omitempty"`
	Counts                             string `json:",omitempty"`
}

type input struct {
	data    []byte
	present bool
	unknown bool
}

func fileChange(a, b input) string {
	switch {
	case !a.unknown && !a.present && !b.unknown && !b.present:
		return "absent"
	case !a.unknown && !a.present && b.present:
		return "added"
	case a.present && !b.unknown && !b.present:
		return "removed"
	case a.unknown || b.unknown:
		return "indeterminate"
	case !bytes.Equal(a.data, b.data):
		return "changed"
	default:
		return "unchanged"
	}
}

type pair struct{ manifest, lock input }

func readPair(ctx context.Context, repo, rev, root string) pair {
	// A symlink or submodule in a directory component can otherwise look absent.
	dir := "."
	for _, component := range strings.Split(root, "/") {
		if component == "." {
			continue
		}
		dir = path.Join(dir, component)
		entry, err := git(ctx, repo, 256, "ls-tree", "--full-tree", rev, "--", dir)
		if err != nil || len(entry) != 0 && !bytes.HasPrefix(entry, []byte("040000 tree ")) {
			return pair{input{unknown: true}, input{unknown: true}}
		}
		if len(entry) == 0 {
			return pair{}
		}
	}
	read := func(name string) input {
		file := path.Join(root, name)
		entry, err := git(ctx, repo, 256, "ls-tree", "--full-tree", rev, "--", file)
		if err != nil {
			return input{unknown: true}
		}
		if len(entry) == 0 {
			return input{}
		}
		if !bytes.HasPrefix(entry, []byte("100644 blob ")) && !bytes.HasPrefix(entry, []byte("100755 blob ")) {
			return input{unknown: true}
		}
		data, err := git(ctx, repo, 16<<20, "cat-file", "blob", rev+":"+file)
		return input{data: data, present: true, unknown: err != nil}
	}
	return pair{read("package.json"), read("pnpm-lock.yaml")}
}

func comparePair(root string, a, b pair) (pairReport, result, bool) {
	p := pairReport{Root: root, Manifest: fileChange(a.manifest, b.manifest), Lockfile: fileChange(a.lock, b.lock), Coverage: "unavailable"}
	switch {
	case a.manifest.unknown || a.lock.unknown || b.manifest.unknown || b.lock.unknown:
		p.Reason = "unsafe or unreadable input"
	case p.Manifest == p.Lockfile && (p.Manifest == "added" || p.Manifest == "removed"):
		p.Reason = "pair " + p.Manifest
	case !a.manifest.present || !a.lock.present || !b.manifest.present || !b.lock.present:
		p.Reason = "incomplete pair"
	default:
		left, err := graph.Parse(a.lock.data, graph.Options{})
		if err != nil {
			p.Reason = "base: " + err.Error()
			break
		}
		right, err := graph.Parse(b.lock.data, graph.Options{})
		if err != nil {
			p.Reason = "head: " + err.Error()
			break
		}
		if left.Importer != "." || right.Importer != "." {
			p.Reason = "expected local importer"
			break
		}
		r, matched := compareGraphs(left, right, p.Lockfile == "changed")
		if r.status == "compared" {
			p.Coverage = "complete"
		} else {
			p.Reason = "incomplete traversal"
			// A partial graph need not have any comparable edges.
			if matched {
				p.Coverage = "partial"
			}
		}
		return p, r, matched
	}
	return p, result{}, false
}

func selectedRoots(ctx context.Context, repo, base, head string, counts bool) rootReport {
	common := mergeBase(ctx, repo, base, head)
	if common == "" {
		return rootReport{Inputs: "indeterminate", Coverage: "unavailable", Reason: "unique merge base unavailable"}
	}
	report := rootReport{Inputs: "unchanged", Coverage: "complete"}
	gap, matched := false, false
	for _, root := range []string{".", "tests", ".github/actions/publish-worker"} {
		a, b := readPair(ctx, repo, common, root), readPair(ctx, repo, head, root)
		p, r, hasMatch := comparePair(root, a, b)
		if p.Manifest == "absent" && p.Lockfile == "absent" {
			continue
		}
		for _, state := range []string{p.Manifest, p.Lockfile} {
			switch state {
			case "added", "removed", "changed":
				report.Inputs = "changed"
			case "indeterminate":
				if report.Inputs != "changed" {
					report.Inputs = "indeterminate"
				}
			}
		}
		if p.Coverage != "complete" {
			gap = true
		}
		if p.Coverage != "unavailable" {
			matched = matched || hasMatch
			if counts {
				p.Counts = versionCounts(r)
			}
			report.total.direct += r.direct
			report.total.transitive += r.transitive
			report.total.downgrades += r.downgrades
			report.total.unknownDirection += r.unknownDirection
		}
		report.Pairs = append(report.Pairs, p)
	}
	switch {
	case len(report.Pairs) == 0:
		report.Inputs, report.Coverage = "none", "none"
	case gap && matched:
		report.Coverage = "partial"
	case gap:
		report.Coverage = "unavailable"
	}
	return report
}

func (r rootReport) summary(counts bool) string {
	if r.Coverage == "none" {
		return "No applicable pnpm input pairs were found in selected locations. No dependency graph comparison was performed."
	}
	inputs := "Could not determine whether selected package.json or pnpm-lock.yaml files changed."
	switch r.Inputs {
	case "unchanged":
		inputs = "No changes to package.json or pnpm-lock.yaml in selected locations."
	case "changed":
		inputs = "Changes to package.json or pnpm-lock.yaml in selected locations."
	}
	coverage := "Some dependency paths could not be compared."
	switch r.Coverage {
	case "unavailable":
		coverage = "No dependency paths could be compared."
	case "complete":
		coverage = "All reachable dependency paths in scope were compared."
	}
	text := "- " + inputs + "\n- " + coverage
	if r.Coverage == "partial" || r.Coverage == "unavailable" {
		text += "\n\nReview the Git diff for package.json and pnpm-lock.yaml changes."
	}
	if counts && r.Coverage != "unavailable" {
		text += "\n\n" + versionCounts(r.total)
	}
	return text
}
