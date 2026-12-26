package main

import (
	"bytes"
	"io"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/semver"
)

type result struct {
	status                         string
	changed                        bool
	direct, transitive, downgrades int
	unknownDirection               int
}

type object map[string]any

// Preserve scalar spelling (including unquoted 9.0), reject duplicate
// keys even outside the graph, and never expand aliases.
func readNode(n *yaml.Node, depth int) (any, bool) {
	if depth > 100 {
		return nil, false
	}
	switch n.Kind {
	case yaml.ScalarNode:
		return n.Value, true
	case yaml.MappingNode:
		fields := object{}
		for i := 0; i < len(n.Content); i += 2 {
			key := n.Content[i]
			if key.Kind != yaml.ScalarNode || key.Tag == "!!merge" {
				return nil, false
			}
			if _, found := fields[key.Value]; found {
				return nil, false
			}
			value, ok := readNode(n.Content[i+1], depth+1)
			if !ok {
				return nil, false
			}
			fields[key.Value] = value
		}
		return fields, true
	case yaml.SequenceNode:
		// Metadata may contain sequences, but no followed edge does.
		for _, item := range n.Content {
			if _, ok := readNode(item, depth+1); !ok {
				return nil, false
			}
		}
		return nil, true
	}
	return nil, false
}

type tree map[string]edge
type edge struct {
	version, context string
	cycle            int
	children         tree
}

var (
	packageName = regexp.MustCompile(`^(@[^/@\s]+/)?[^/@\s]+$`)
	reference   = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+([-+][a-zA-Z0-9.+-]+)?(\([^)]+\))*$`)
)

func snapshot(data []byte, r *result) (string, tree, bool) {
	d := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if d.Decode(&doc) != nil || len(doc.Content) != 1 || d.Decode(&yaml.Node{}) != io.EOF {
		return "", nil, false
	}
	value, ok := readNode(doc.Content[0], 0)
	root, _ := value.(object)
	importers, _ := root["importers"].(object)
	if !ok || root["lockfileVersion"] != "9.0" || len(importers) != 1 {
		return "", nil, false
	}
	snapshots, valid := root["snapshots"].(object)
	if _, present := root["snapshots"]; present && !valid {
		return "", nil, false
	}

	// Bound work per snapshot, including added and removed branches.
	budget := 50000
	ancestors := map[string]int{}
	var walk func(object) tree
	walk = func(node object) tree {
		refs := map[string]string{}
		for _, section := range []string{"dependencies", "devDependencies", "optionalDependencies"} {
			raw, exists := node[section]
			if !exists {
				continue
			}
			deps, ok := raw.(object)
			if !ok {
				r.status = "partial"
				return nil
			}
			for name, v := range deps {
				if len(ancestors) == 0 {
					spec, _ := v.(object)
					v = spec["version"]
				}
				ref, _ := v.(string)
				if prev, seen := refs[name]; seen && prev != ref {
					ref = ""
				}
				refs[name] = ref
			}
		}
		budget -= len(refs)
		if budget < 0 || len(refs) == 0 {
			return nil
		}
		out := tree{}
		for name, ref := range refs {
			id := name + "@" + ref
			child, ok := snapshots[id].(object)
			if !ok || len(ancestors) >= 100 || !packageName.MatchString(name) || !reference.MatchString(ref) {
				r.status = "partial"
				continue
			}
			version, context, _ := strings.Cut(ref, "(")
			e := edge{version: version, context: context, cycle: ancestors[id]}
			if e.cycle == 0 {
				ancestors[id] = len(ancestors) + 1
				e.children = walk(child)
				delete(ancestors, id)
				if budget < 0 {
					return nil
				}
			}
			out[name] = e
		}
		return out
	}
	for name, v := range importers {
		node, ok := v.(object)
		if !ok {
			return "", nil, false
		}
		t := walk(node)
		return name, t, budget >= 0
	}
	return "", nil, false
}

func compare(before, after []byte) result {
	r := result{changed: !bytes.Equal(before, after), status: "compared"}
	left, a, ok := snapshot(before, &r)
	if !ok {
		return result{status: "unsupported"}
	}
	right, b, ok := snapshot(after, &r)
	if !ok || left != right {
		return result{status: "unsupported"}
	}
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
	match(a, b, true)
	return r
}
