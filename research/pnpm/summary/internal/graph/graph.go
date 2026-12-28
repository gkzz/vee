// Package graph parses pnpm lockfiles and walks reachable snapshot references.
package graph

import (
	"bytes"
	"errors"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

type object map[string]any

// Preserve scalar spelling (including unquoted 9.0), reject duplicate
// keys even outside the graph, and never expand aliases.
func readNode(n *yaml.Node, depth int) (any, error) {
	if depth > 100 {
		return nil, errors.New("YAML nesting limit exceeded")
	}
	switch n.Kind {
	case yaml.AliasNode:
		return nil, errors.New("unsupported YAML alias")
	case yaml.ScalarNode:
		return n.Value, nil
	case yaml.MappingNode:
		fields := object{}
		for i := 0; i < len(n.Content); i += 2 {
			key := n.Content[i]
			if key.Kind != yaml.ScalarNode || key.Tag == "!!merge" {
				return nil, errors.New("unsupported YAML mapping key")
			}
			if _, found := fields[key.Value]; found {
				return nil, errors.New("duplicate YAML key")
			}
			value, err := readNode(n.Content[i+1], depth+1)
			if err != nil {
				return nil, err
			}
			fields[key.Value] = value
		}
		return fields, nil
	case yaml.SequenceNode:
		// Metadata may contain sequences, but no followed edge does.
		items := []any{}
		for _, item := range n.Content {
			value, err := readNode(item, depth+1)
			if err != nil {
				return nil, err
			}
			items = append(items, value)
		}
		return items, nil
	}
	return nil, errors.New("unsupported YAML structure")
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

// Result holds a single importer and its reachable dependencies.
type Result struct {
	Importer         string
	Importers        object
	Overrides        object
	OverrideKeys     []string
	InvalidOverrides bool
	Steps            []step
	Unvisited        []string
	Partial          bool
	Names            []string
	Versions         map[string][]string
	root             tree
}

type source struct {
	Section string  `json:"section"`
	Ref     *string `json:"ref"`
}

// Parent and Cycle use one-based indices. Zero denotes the importer or no cycle.
type step struct {
	Parent int
	Name   *string
	Refs   []source
	Reason string
	Cycle  int
}

// Options preserves differences between the public and private traversal inputs.
type Options struct {
	CountDocumentRoot   bool // Include the document root in the YAML depth limit.
	KeepInvalidImporter bool // Record a gap instead of rejecting a malformed importer.
}

// Parse reads one lockfile snapshot without resolving external references.
func Parse(data []byte, opts Options) (*Result, error) {
	d := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if d.Decode(&doc) != nil || len(doc.Content) != 1 {
		return nil, errors.New("invalid YAML document")
	}
	if err := d.Decode(&yaml.Node{}); err == nil {
		return nil, errors.New("expected a single document in the stream, but found more")
	} else if err != io.EOF {
		return nil, errors.New("invalid YAML document")
	}
	depth := 0
	if opts.CountDocumentRoot {
		depth = 1
	}
	value, err := readNode(doc.Content[0], depth)
	if err != nil {
		return nil, err
	}
	root, ok := value.(object)
	if !ok {
		return nil, errors.New("expected YAML mapping")
	}
	if root["lockfileVersion"] != "9.0" {
		return nil, errors.New("expected lockfileVersion 9.0")
	}
	importers, _ := root["importers"].(object)
	if len(importers) != 1 {
		return nil, errors.New("expected one importer")
	}
	snapshots, valid := root["snapshots"].(object)
	if _, present := root["snapshots"]; present && !valid {
		return nil, errors.New("invalid snapshots")
	}
	g := &Result{Importers: importers, Steps: []step{}, Unvisited: []string{}, Versions: map[string][]string{}}
	if raw, present := root["overrides"]; present {
		g.Overrides, ok = raw.(object)
		g.InvalidOverrides = !ok
		// Keep the author's selector order in private reports.
		fields := doc.Content[0].Content
		for i := 0; i < len(fields); i += 2 {
			if fields[i].Value == "overrides" && ok {
				keys := fields[i+1].Content
				for j := 0; j < len(keys); j += 2 {
					g.OverrideKeys = append(g.OverrideKeys, keys[j].Value)
				}
			}
		}
	}
	for name, raw := range importers {
		g.Importer = name
		node, ok := raw.(object)
		if !ok {
			if opts.KeepInvalidImporter {
				g.Partial = true
				g.Steps = append(g.Steps, step{Parent: 0, Reason: "invalid dependency table", Refs: []source{}})
				for id := range snapshots {
					g.Unvisited = append(g.Unvisited, id)
				}
				slices.Sort(g.Unvisited)
				return g, nil
			}
			return nil, errors.New("invalid importer")
		}
		w := walker{Result: g, snapshots: snapshots, ancestors: map[string]int{}, reached: map[string]bool{}, budget: 50000}
		g.root = w.visit(node, 0)
		if w.budget < 0 {
			return nil, errors.New("path limit exceeded")
		}
		for id := range snapshots {
			if !w.reached[id] {
				g.Unvisited = append(g.Unvisited, id)
			}
		}
		slices.Sort(g.Unvisited)
		for name, versions := range g.Versions {
			slices.Sort(versions)
			g.Versions[name] = slices.Compact(versions)
		}
	}
	return g, nil
}

type walker struct {
	*Result
	snapshots object
	ancestors map[string]int
	reached   map[string]bool
	budget    int
}

func (w *walker) visit(node object, parent int) tree {
	refs := map[string][]source{}
	for _, section := range []string{"dependencies", "devDependencies", "optionalDependencies"} {
		raw, exists := node[section]
		if !exists {
			continue
		}
		deps, ok := raw.(object)
		if !ok {
			w.Partial = true
			w.Steps = append(w.Steps, step{Parent: parent, Reason: "invalid " + section, Refs: []source{}})
			return nil
		}
		for name, v := range deps {
			if parent == 0 {
				spec, _ := v.(object)
				v = spec["version"]
			}
			src := source{Section: section}
			if ref, ok := v.(string); ok {
				src.Ref = &ref
			}
			refs[name] = append(refs[name], src)
		}
	}
	w.budget -= len(refs)
	if w.budget < 0 || len(refs) == 0 {
		return nil
	}
	out := tree{}
	for _, name := range slices.Sorted(maps.Keys(refs)) {
		s := step{Parent: parent, Name: &name, Refs: refs[name]}
		var ref string
		if s.Refs[0].Ref != nil {
			ref = *s.Refs[0].Ref
		}
		id := name + "@" + ref
		child, valid := w.snapshots[id].(object)
		switch {
		case ambiguous(s.Refs):
			s.Reason = "ambiguous"
		case !packageName.MatchString(name) || !reference.MatchString(ref):
			s.Reason = "unsupported reference"
		case !valid:
			s.Reason = "missing or invalid snapshot"
		case len(w.ancestors) >= 100:
			s.Reason = "depth limit"
		}
		s.Cycle = w.ancestors[id]
		w.Steps = append(w.Steps, s)
		if s.Reason != "" {
			w.Partial = true
			continue
		}
		version, context, _ := strings.Cut(ref, "(")
		if !w.reached[id] {
			if _, seen := w.Versions[name]; !seen {
				w.Names = append(w.Names, name)
			}
			w.Versions[name] = append(w.Versions[name], version)
			w.reached[id] = true
		}
		e := edge{version: version, context: context, cycle: s.Cycle}
		if s.Cycle == 0 {
			w.ancestors[id] = len(w.ancestors) + 1
			e.children = w.visit(child, len(w.Steps))
			delete(w.ancestors, id)
			if w.budget < 0 {
				return nil
			}
		}
		out[name] = e
	}
	return out
}

func ambiguous(refs []source) bool {
	first := refs[0].Ref
	for _, src := range refs[1:] {
		if (first == nil) != (src.Ref == nil) || first != nil && *first != *src.Ref {
			return true
		}
	}
	return false
}
