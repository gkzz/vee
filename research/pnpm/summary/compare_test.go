package main

import (
	"strings"
	"testing"
)

func TestCompareDirectOptionalAndDeduplicatedDowngrade(t *testing.T) {
	before := []byte(`lockfileVersion: '9.0'
importers:
  .:
    dependencies:
      app:
        specifier: '*'
        version: 2.0.0
      left:
        specifier: '*'
        version: 1.0.0
      right:
        specifier: '*'
        version: 1.0.0
    optionalDependencies:
      addon:
        specifier: '*'
        version: 1.0.0
snapshots:
  app@2.0.0: {}
  left@1.0.0:
    dependencies:
      shared: 2.0.0
  right@1.0.0:
    dependencies:
      shared: 2.0.0
  addon@1.0.0: {}
  addon@2.0.0: {}
  shared@2.0.0: {}
  shared@1.0.0: {}
`)
	after := []byte(`lockfileVersion: '9.0'
importers:
  .:
    dependencies:
      app:
        specifier: '*'
        version: 1.0.0
      left:
        specifier: '*'
        version: 1.0.0
      right:
        specifier: '*'
        version: 1.0.0
    optionalDependencies:
      addon:
        specifier: '*'
        version: 2.0.0
snapshots:
  app@1.0.0: {}
  left@1.0.0:
    dependencies:
      shared: 1.0.0
  right@1.0.0:
    dependencies:
      shared: 1.0.0
  addon@1.0.0: {}
  addon@2.0.0: {}
  shared@2.0.0: {}
  shared@1.0.0: {}
`)
	r := compare(before, after)
	if r.status != "compared" || !r.changed || r.direct != 2 || r.transitive != 1 || r.downgrades != 1 {
		t.Fatalf("unexpected comparison: %+v", r)
	}
}

func TestCompareRejectsMultipleDocumentsAndDuplicateKeys(t *testing.T) {
	valid := []byte(`lockfileVersion: '9.0'
importers:
  .: {}
snapshots: {}
`)
	inputs := map[string][]byte{
		"multiple documents": []byte(string(valid) + "---\nlockfileVersion: '9.0'\nimporters: {}\nsnapshots: {}\n"),
		"duplicate key": []byte(`lockfileVersion: '9.0'
importers:
  .: {}
  .: {}
snapshots: {}
`),
	}
	for name, input := range inputs {
		t.Run(name, func(t *testing.T) {
			if r := compare(input, valid); r.status != "unsupported" {
				t.Fatalf("status = %q, want unsupported", r.status)
			}
		})
	}
}

func TestCompareMissingSnapshotAndAmbiguousEdgesArePartial(t *testing.T) {
	missing := []byte(`lockfileVersion: '9.0'
importers:
  .:
    dependencies:
      pkg:
        specifier: '*'
        version: 1.0.0
snapshots: {}
`)
	r := compare(missing, missing)
	if r.status != "partial" {
		t.Fatalf("missing snapshot status = %q, want partial", r.status)
	}
	ambiguous := []byte(`lockfileVersion: '9.0'
importers:
  .:
    dependencies:
      pkg:
        specifier: '*'
        version: 1.0.0
    optionalDependencies:
      pkg:
        specifier: '*'
        version: 2.0.0
snapshots:
  pkg@1.0.0: {}
  pkg@2.0.0: {}
`)
	if r := compare(ambiguous, ambiguous); r.status != "partial" {
		t.Fatalf("ambiguous edge status = %q, want partial", r.status)
	}
}

func TestCompareDifferentCycleBoundaryIsPartial(t *testing.T) {
	before := []byte(`lockfileVersion: '9.0'
importers:
  .:
    dependencies:
      pkg:
        specifier: '*'
        version: 1.0.0
snapshots:
  pkg@1.0.0:
    dependencies:
      pkg: 1.0.0
`)
	after := []byte(`lockfileVersion: '9.0'
importers:
  .:
    dependencies:
      pkg:
        specifier: '*'
        version: 1.0.0
snapshots:
  pkg@1.0.0:
    dependencies:
      pkg: 2.0.0
  pkg@2.0.0: {}
`)
	if r := compare(before, after); r.status != "partial" {
		t.Fatalf("status = %q, want partial", r.status)
	}
}

func TestSummaryUnchangedPartialAndOptInCounts(t *testing.T) {
	r := result{status: "partial", changed: false, direct: 1, transitive: 2, downgrades: 1}
	want := "Root pnpm lockfile unchanged.\n\nPartial comparison. Some paths could not be compared."
	if got := summary(r, false); got != want {
		t.Fatalf("summary = %q, want %q", got, want)
	}
	r.changed = true
	plain := summary(r, false)
	if plain != "Partial comparison. Some paths could not be compared." || strings.Contains(plain, "1 direct") {
		t.Fatalf("unexpected blind summary: %q", plain)
	}
	counted := summary(r, true)
	const counts = "Version changes on matched paths: 1 direct, 2 transitive, transitive downgrades: 1"
	if !strings.HasSuffix(counted, counts) || strings.Contains(counted, "hidden-name") {
		t.Fatalf("unexpected counted summary: %q", counted)
	}
}

func TestPeerContextBlocksDescendantChanges(t *testing.T) {
	before := `lockfileVersion: 9.0
importers:
  .:
    devDependencies:
      '@org/tool': {version: '1.0.0(peer@1)'}
snapshots:
  '@org/tool@1.0.0(peer@1)':
    dependencies: {child: 2.0.0}
  child@2.0.0: {}
`
	after := strings.NewReplacer("peer@1", "peer@2", "2.0.0", "1.0.0").Replace(before)
	r := compare([]byte(before), []byte(after))
	if r.status != "partial" || r.transitive != 0 {
		t.Fatal(r)
	}
}

func TestUnsupportedInputLeaksNoSourceOrCounts(t *testing.T) {
	for _, raw := range []string{
		"", "---", "---\n# empty\n", "  \n",
		"::warning::private: [",
		"lockfileVersion: 9.0\nimporters: {.: {}, other: {}}",
		"lockfileVersion: 9.0\nimporters: {.: &a {}}\nsnapshots: *a",
	} {
		r := compare([]byte(raw), []byte(raw))
		if got := summary(r, true); got != "Unsupported pnpm lockfile input." {
			t.Fatal(got)
		}
	}
}

func TestUnknownDirection(t *testing.T) {
	lock := func(version string) []byte {
		return []byte(strings.ReplaceAll(`lockfileVersion: 9.0
importers:
  .: {dependencies: {app: {version: 1.0.0}}}
snapshots:
  app@1.0.0: {dependencies: {lib: VERSION}}
  lib@VERSION: {}
`, "VERSION", version))
	}
	for _, pair := range [][2]string{
		{"1.0.0+one", "1.0.0+two"},
		{"1.0.0-01", "2.0.0"},
		{"2.0.0", "1.0.0-01"},
	} {
		r := compare(lock(pair[0]), lock(pair[1]))
		if r.transitive != 1 || r.downgrades != 0 || !strings.HasSuffix(summary(r, true), "unknown transitive direction: 1") {
			t.Errorf("%v: %s", pair, summary(r, true))
		}
	}
}

func TestUnmatchedPathsKeepMatchedChanges(t *testing.T) {
	lock := func(version, extra string) []byte {
		return []byte(`lockfileVersion: 9.0
importers:
  .: {dependencies: {app: {version: 1.0.0}}}
snapshots:
  app@1.0.0:
    dependencies: {shared: ` + version + extra + `}
  shared@` + version + `: {}
  left@1.0.0: {}
  right@1.0.0: {}
`)
	}
	for _, tc := range []struct{ name, before, after string }{
		{"added", "", ", left: 1.0.0"},
		{"removed", ", left: 1.0.0", ""},
		{"replaced", ", left: 1.0.0", ", right: 1.0.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := compare(lock("2.0.0", tc.before), lock("1.0.0", tc.after))
			if r.status != "partial" || r.transitive != 1 || r.downgrades != 1 {
				t.Fatalf("unexpected coverage or counts: %+v", r)
			}
		})
	}
}

func TestPublicImporterAndMetadataLimits(t *testing.T) {
	bad := []byte("lockfileVersion: '9.0'\nimporters: {.: null}\n")
	if got := compare(bad, bad).status; got != "unsupported" {
		t.Fatalf("invalid importer: %s", got)
	}
	for depth, want := range map[int]string{99: "compared", 100: "unsupported"} {
		data := []byte("lockfileVersion: '9.0'\nimporters: {.: {}}\nmetadata: " +
			strings.Repeat("[", depth) + "x" + strings.Repeat("]", depth))
		if got := compare(data, data).status; got != want {
			t.Fatalf("metadata depth %d: got %s, want %s", depth, got, want)
		}
	}
}
