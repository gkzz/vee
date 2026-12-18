package cli

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The four devDependencies in gkzz/dotfiles#100 (79466bb...fba0591).
const dotfilesBefore = `{
  "devDependencies": {
    "textlint": "15.8.0",
    "textlint-rule-en-max-word-count": "2.0.1",
    "textlint-rule-preset-ja-technical-writing": "12.1.0",
    "textlint-rule-write-good": "2.0.0"
  }
}`

func TestPackageJSONSpike(t *testing.T) {
	for _, tc := range []struct{ name, before, after, want string }{
		{"dotfiles", dotfilesBefore, strings.Replace(dotfilesBefore, "15.8.0", "16.1.4", 1),
			"devDependencies ↑ textlint  15.8.0 → 16.1.4\n"},
		{"mixed", `{"dependencies":{"z":"1.2.0","old":"1.0.0","a":"1.10.0"},"devDependencies":{"a":"2.0.0"}}`,
			`{"dependencies":{"z":"1.10.0","a":"1.2.0"},"devDependencies":{"a":"2.0.0","@demo/new":"0.2.0"}}`,
			`dependencies ↓ a  1.10.0 → 1.2.0
dependencies - old  1.0.0
dependencies ↑ z  1.2.0 → 1.10.0
devDependencies + @demo/new  0.2.0
`},
		{"ignore unrelated fields", `{"scripts":{},"peerDependencies":{"a":"*"}}`, `{}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := comparePackageJSON(tc.before, tc.after)
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
			t.Log("\n" + got)
		})
	}
}

func TestPackageJSONSpikeRejectsUnsupportedInput(t *testing.T) {
	for _, bad := range []string{
		`{`,
		`null`,
		`{"dependencies":null}`,
		`{"dependencies":{"a":"^1.2.3"}}`,
		`{"devDependencies":{"a":"1.2"}}`,
		`{"dependencies":{"a":"01.2.3"}}`,
		`{"dependencies":{"a":"1.0.0-beta"}}`,
		`{"dependencies":{"a":null}}`,
	} {
		for _, pair := range [][2]string{{bad, "{}"}, {"{}", bad}} {
			if got, err := comparePackageJSON(pair[0], pair[1]); err == nil || got != "" {
				t.Errorf("%s: got %q, %v", bad, got, err)
			}
		}
	}
}

// This experiment compares two supplied documents. It never participates in
// Git capture or the public CLI. Reject unsupported values on either side.
func comparePackageJSON(before, after string) (string, error) {
	var docs [2]map[string]json.RawMessage
	for i, input := range []string{before, after} {
		if err := json.Unmarshal([]byte(input), &docs[i]); err != nil {
			return "", err
		}
		if docs[i] == nil {
			return "", fmt.Errorf("expected a package.json object")
		}
	}
	var out strings.Builder
	for _, section := range []string{"dependencies", "devDependencies"} {
		var versions [2]map[string]string
		names := map[string]bool{}
		for i, doc := range docs {
			raw, ok := doc[section]
			if !ok {
				continue
			}
			if err := json.Unmarshal(raw, &versions[i]); err != nil || versions[i] == nil {
				return "", fmt.Errorf("expected a map of strings in %s", section)
			}
			for name, version := range versions[i] {
				if !exactTriple.MatchString(version) {
					return "", fmt.Errorf("unsupported %s version for %q: %q", section, name, version)
				}
				names[name] = true
			}
		}
		for _, name := range slices.Sorted(maps.Keys(names)) {
			old, next := versions[0][name], versions[1][name]
			if old == next {
				continue
			}
			marker, values := packageVersionPair(old, next)
			fmt.Fprintf(&out, "%s %s %s  %s\n", section, marker, diffText(name), values)
		}
	}
	return out.String(), nil
}

var exactTriple = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// The existing classifier expects Go's v prefix. Only adapt validated
// numeric triples and keep their original spelling in the output.
func packageVersionPair(old, next string) (string, string) {
	if old == "" || next == "" {
		return diffVersions(old, next)
	}
	marker, _ := diffVersions("v"+old, "v"+next)
	return marker, old + " → " + next
}
