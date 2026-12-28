package graph

// VisitMatches calls visit for each comparable edge, including unchanged edges.
// It returns false if any path could not be paired. A cycle's closing edge
// remains comparable even when its ancestry differs.
func VisitMatches(left, right *Result, visit func(name, before, after string, direct bool)) bool {
	complete := !left.Partial && !right.Partial
	var match func(tree, tree, bool)
	match = func(old, next tree, direct bool) {
		if len(old) != len(next) {
			complete = false
		}
		for name, x := range old {
			y, found := next[name]
			if !found || x.context != y.context {
				complete = false
				continue
			}
			visit(name, x.version, y.version, direct)
			if x.cycle != y.cycle {
				complete = false
				continue
			}
			match(x.children, y.children, false)
		}
	}
	match(left.root, right.root, true)
	return complete
}
