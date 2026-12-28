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

func TestVisitMatchesVisitsOneSidedCycleBeforeStopping(t *testing.T) {
	const cycle = `lockfileVersion: '9.0'
importers:
  .:
    dependencies:
      app: {version: 1.0.0}
snapshots:
  app@1.0.0:
    dependencies:
      app: 1.0.0
`
	const branch = `  app@2.0.0:
    dependencies:
      leaf: 3.0.0
  leaf@3.0.0: {}
`
	parse := func(lock string) *Result {
		t.Helper()
		g, err := Parse([]byte(lock), Options{})
		if err != nil || g.Partial {
			t.Fatalf("expected a complete graph, got %+v, %v", g, err)
		}
		return g
	}
	closed := parse(cycle)
	open := strings.Replace(cycle, "app: 1.0.0", "app: 2.0.0", 1)
	for _, tc := range []struct {
		name        string
		left, right *Result
		old, next   string
	}{
		{"left", closed, parse(open + branch), "1.0.0", "2.0.0"},
		{"right", parse(open + branch), closed, "2.0.0", "1.0.0"},
		{"no descendants", closed, parse(open + "  app@2.0.0: {}\n"), "1.0.0", "2.0.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var direct, transitive int
			complete := VisitMatches(tc.left, tc.right, func(name, before, after string, root bool) {
				if name != "app" {
					t.Fatalf("unexpected visit beyond cycle boundary: %s", name)
				}
				if root {
					direct++
					if before != "1.0.0" || after != before {
						t.Fatalf("root = %s -> %s", before, after)
					}
					return
				}
				transitive++
				if before != tc.old || after != tc.next {
					t.Fatalf("closing edge = %s -> %s, want %s -> %s", before, after, tc.old, tc.next)
				}
			})
			if complete || direct != 1 || transitive != 1 {
				t.Fatalf("complete=%v direct=%d transitive=%d", complete, direct, transitive)
			}
		})
	}
}
