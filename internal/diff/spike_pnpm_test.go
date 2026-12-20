package diff

import (
	"reflect"
	"testing"
)

func TestPNPMLock(t *testing.T) {
	input := `lockfileVersion: '9.0'
importers:
  .:
    dependencies:
      alpha:
        specifier: ^1.2.0
        version: 1.2.3
      '@scope/beta':
        specifier: ^2.0.0
        version: 2.1.0(peer@3.0.0)
    devDependencies:
      tool:
        specifier: 4.0.0
        version: 4.0.0
  apps/web:
    dependencies:
      alpha:
        specifier: ^1.0.0
        version: 1.0.2
packages:
  alpha@1.2.3:
    resolution: {integrity: sha512-example}
  '@scope/beta@2.1.0':
    resolution: {integrity: sha512-example}
  alpha@1.0.2: {}
  tool@4.0.0: {}
  peer@3.0.0: {}
`
	got, err := pnpmLock(input)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"importer:.:dependencies:alpha":        "1.2.3",
		"importer:.:dependencies:@scope/beta":  "2.1.0(peer@3.0.0)",
		"importer:.:devDependencies:tool":      "4.0.0",
		"importer:apps/web:dependencies:alpha": "1.0.2",
		"package:alpha@1.2.3":                  "1.2.3",
		"package:@scope/beta@2.1.0":            "2.1.0",
		"package:alpha@1.0.2":                  "1.0.2",
		"package:tool@4.0.0":                   "4.0.0",
		"package:peer@3.0.0":                   "3.0.0",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestPNPMLockRejectsOtherVersionsAndInvalidYAML(t *testing.T) {
	for _, input := range []string{
		"lockfileVersion: '8.0'\nimporters: {}\npackages: {}\n",
		"lockfileVersion: '9.0'\nimporters: [\n",
	} {
		if _, err := pnpmLock(input); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}

func TestPNPMLockEmptyImporter(t *testing.T) {
	result, err := pnpmLock("lockfileVersion: '9.0'\nimporters:\n  .: {}\n")
	if err != nil || len(result) != 0 {
		t.Fatalf("got %v, %v", result, err)
	}
}
