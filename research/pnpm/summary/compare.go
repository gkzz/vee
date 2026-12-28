package main

import (
	"bytes"

	"github.com/gkzz/vee/research/pnpm/summary/internal/graph"
	"golang.org/x/mod/semver"
)

type result struct {
	status                         string
	changed                        bool
	direct, transitive, downgrades int
	unknownDirection               int
}

func compare(before, after []byte) result {
	left, err := graph.Parse(before, graph.Options{})
	if err != nil {
		return result{status: "unsupported"}
	}
	right, err := graph.Parse(after, graph.Options{})
	if err != nil || left.Importer != right.Importer {
		return result{status: "unsupported"}
	}
	r, _ := compareGraphs(left, right, !bytes.Equal(before, after))
	return r
}

func compareGraphs(left, right *graph.Result, changed bool) (result, bool) {
	matched := false
	r := result{changed: changed, status: "compared"}
	seen := map[[3]string]bool{}
	complete := graph.VisitMatches(left, right, func(name, before, after string, direct bool) {
		matched = true
		if before == after {
			return
		}
		if direct {
			r.direct++
			return
		}
		key := [3]string{name, before, after}
		if seen[key] {
			return
		}
		seen[key] = true
		r.transitive++
		from, to := "v"+before, "v"+after
		switch order := semver.Compare(from, to); {
		case !semver.IsValid(from) || !semver.IsValid(to) || order == 0:
			r.unknownDirection++
		case order > 0:
			r.downgrades++
		}
	})
	if !complete {
		r.status = "partial"
	}
	return r, matched
}
