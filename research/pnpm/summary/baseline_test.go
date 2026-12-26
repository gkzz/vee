package main

import (
	"os"
	"testing"
)

func TestTraversalBaseline(t *testing.T) {
	read := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile("../testdata/traversal/pnpm-lock." + name + ".yaml")
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	before := read("base")
	const partial = "Partial comparison. Some paths could not be compared."
	for _, tc := range []struct {
		name  string
		want  result
		blind string
	}{
		{"base", result{status: "compared"}, "Root pnpm lockfile unchanged."},
		{"downgrade", result{status: "compared", changed: true, transitive: 1, downgrades: 1}, "Compared reachable paths in the root pnpm lockfile."},
		{"peer", result{status: "partial", changed: true}, partial},
		{"ambiguous", result{status: "partial", changed: true}, partial},
		{"removed", result{status: "partial", changed: true, transitive: 1, downgrades: 1}, partial},
		{"unsupported", result{status: "unsupported"}, "Unsupported pnpm lockfile input."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := compare(before, read(tc.name))
			if got != tc.want {
				t.Errorf("comparison = %+v, want %+v", got, tc.want)
			}
			if text := summary(got, false); text != tc.blind {
				t.Errorf("blind summary = %q, want %q", text, tc.blind)
			}
		})
	}
}
