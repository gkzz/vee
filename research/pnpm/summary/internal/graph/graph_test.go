package graph

import (
	"strings"
	"testing"
)

func TestParseOptions(t *testing.T) {
	const empty = "lockfileVersion: '9.0'\nimporters: {.: {}}\n"
	g, err := Parse([]byte(empty), Options{})
	if err != nil || g.Partial || len(g.Steps) != 0 {
		t.Fatalf("empty graph = %+v, %v", g, err)
	}

	invalid := []byte("lockfileVersion: '9.0'\nimporters: {.: null}\n")
	if _, err := Parse(invalid, Options{}); err == nil {
		t.Fatal("accepted invalid importer")
	}
	g, err = Parse(invalid, Options{KeepInvalidImporter: true})
	if err != nil || !g.Partial || len(g.Steps) != 1 || g.Steps[0].Reason != "invalid dependency table" {
		t.Fatalf("expected an importer gap, got %+v, %v", g, err)
	}

	deep := []byte(empty + "metadata: " + strings.Repeat("[", 99) + "x" + strings.Repeat("]", 99))
	if _, err := Parse(deep, Options{}); err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(deep, Options{CountDocumentRoot: true}); err == nil {
		t.Fatal("expected document root to count towards the nesting limit")
	}
}

func TestVisitMatchesKeepsComparableEdges(t *testing.T) {
	const lock = `lockfileVersion: '9.0'
importers:
  .:
    dependencies:
      app: {version: 1.0.0}
snapshots:
  app@1.0.0:
    dependencies:
      app: 1.0.0
      lib: 2.0.0
  lib@2.0.0: {}
`
	left, err := Parse([]byte(lock), Options{})
	if err != nil {
		t.Fatal(err)
	}
	right, err := Parse([]byte(strings.Replace(lock, "      lib: 2.0.0\n", "", 1)), Options{})
	if err != nil {
		t.Fatal(err)
	}
	var direct, transitive int
	complete := VisitMatches(left, right, func(name, before, after string, root bool) {
		if name != "app" || before != "1.0.0" || after != before {
			t.Fatalf("unexpected match %s: %s -> %s", name, before, after)
		}
		if root {
			direct++
		} else {
			transitive++
		}
	})
	if complete || direct != 1 || transitive != 1 {
		t.Fatalf("complete=%v direct=%d transitive=%d", complete, direct, transitive)
	}
}
