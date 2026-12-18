package diff

import (
	"slices"
	"testing"
)

func TestCompareLocalDeclarations(t *testing.T) {
	before := Inventory{"go.mod": {ID: "old", Regular: true}, "other/go.mod": {ID: "unchanged", Regular: true}}
	after := Inventory{"go.mod": {ID: "new", Regular: true}, "other/go.mod": {ID: "unchanged", Regular: true}}
	read := func(id string) (string, error) {
		switch id {
		case "old":
			return "module example.org/app\ngo 1.24\nrequire example.org/lib v1.2.0\n", nil
		case "new":
			return "module example.org/app\ngo 1.25\nrequire example.org/lib v1.1.0\n", nil
		default:
			t.Fatalf("unexpected content read: %q", id)
			return "", nil
		}
	}
	got, err := Compare(before, after, []string{"go.mod"}, read)
	if err != nil {
		t.Fatal(err)
	}
	want := []RequirementChange{{
		Path: "go.mod", Module: "example.org/lib", Before: "v1.2.0", After: "v1.1.0", ProjectGo: "1.25",
	}}
	if !slices.Equal(got.Requirements, want) || len(got.ComparisonIssues) != 0 || len(got.Reasons) != 0 {
		t.Fatalf("Compare = %+v, want %v without diagnostics", got, want)
	}
}

func TestCompareRejectsInvalidPathsBeforeReading(t *testing.T) {
	read := func(id string) (string, error) {
		t.Fatalf("unexpected content read: %q", id)
		return "", nil
	}
	for _, name := range []string{"", ".", "..", "../go.mod", "a/../go.mod", "./go.mod", "a//go.mod", "dir/", "a\x00/go.mod"} {
		if _, err := Compare(nil, nil, []string{name}, read); err == nil {
			t.Errorf("accepted changed path %q", name)
		}
	}
	valid := Inventory{"go.mod": {ID: "valid", Regular: true}}
	invalid := Inventory{"/backend/go.mod": {ID: "invalid", Regular: true}}
	if _, err := Compare(nil, invalid, []string{"/backend/go.mod"}, read); err == nil {
		t.Error("accepted absolute path for an added manifest")
	}
	if _, err := Compare(nil, nil, []string{"/backend/go.mod"}, read); err == nil {
		t.Error("accepted absolute changed path")
	}
	if _, err := Compare(invalid, valid, []string{"go.mod"}, read); err == nil {
		t.Error("accepted absolute path in before inventory")
	}
	if _, err := Compare(valid, invalid, []string{"go.mod"}, read); err == nil {
		t.Error("accepted absolute path in after inventory")
	}
}
