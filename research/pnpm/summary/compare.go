package main

import (
	"bytes"

	"golang.org/x/mod/semver"
)

type result struct {
	status                         string
	changed                        bool
	direct, transitive, downgrades int
	unknownDirection               int
}

func compare(before, after []byte) result {
	left, err := parse(before)
	if err != nil {
		return result{status: "unsupported"}
	}
	right, err := parse(after)
	if err != nil || left.Importer != right.Importer {
		return result{status: "unsupported"}
	}
	r, _ := compareGraphs(left, right, !bytes.Equal(before, after))
	return r
}

func compareGraphs(left, right *graph, changed bool) (result, bool) {
	matched := false
	r := result{changed: changed, status: "compared"}
	seen := map[[3]string]bool{}
	var match func(tree, tree, bool)
	match = func(old, next tree, direct bool) {
		// Size catches additions. Missing keys also catch equal-size replacements.
		if len(old) != len(next) {
			r.status = "partial"
		}
		for name, x := range old {
			y, found := next[name]
			if !found {
				r.status = "partial"
				continue
			}
			if x.context != y.context {
				r.status = "partial"
				continue
			}
			matched = true
			if x.version != y.version {
				key := [3]string{name, x.version, y.version}
				if direct {
					r.direct++
				} else if !seen[key] {
					seen[key] = true
					r.transitive++
					from, to := "v"+x.version, "v"+y.version
					switch order := semver.Compare(from, to); {
					case !semver.IsValid(from) || !semver.IsValid(to) || order == 0:
						r.unknownDirection++
					case order > 0:
						r.downgrades++
					}
				}
			}
			// The closing edge itself is comparable even when ancestry differs.
			if x.cycle != y.cycle {
				r.status = "partial"
				continue
			}
			match(x.children, y.children, false)
		}
	}
	if left.Partial || right.Partial {
		r.status = "partial"
	}
	match(left.root, right.root, true)
	return r, matched
}
