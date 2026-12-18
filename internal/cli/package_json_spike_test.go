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
		{"unchanged workspace", `{"dependencies":{"a":"workspace:*","b":"1.0.0"}}`,
			`{"dependencies":{"a":"workspace:*","b":"1.0.1"}}`, "dependencies ↑ b  1.0.0 → 1.0.1\n"},
		{"alias and range", `{"devDependencies":{"a":"npm:react@19-canary","b":"^1.0.0"}}`,
			`{"devDependencies":{"a":"npm:react@19-next","b":"1.0.0"}}`,
			`devDependencies ? a  npm:react@19-canary → npm:react@19-next (version ordering unknown)
devDependencies ? b  ^1.0.0 → 1.0.0 (version ordering unknown)
`},
		{"presence", `{"dependencies":{"a":"workspace:*"}}`, `{"dependencies":{"b":"~1.2.3"}}`,
			"dependencies - a  workspace:*\ndependencies + b  ~1.2.3\n"},
		{"Go-like versions", `{"dependencies":{"a":"v1.0.0"}}`, `{"dependencies":{"a":"v2.0.0"}}`,
			"dependencies ? a  v1.0.0 → v2.0.0 (version ordering unknown)\n"},
		{"empty string is present", `{"dependencies":{"a":""}}`, `{"dependencies":{"a":"1.0.0"}}`,
			"dependencies ? a  \"\" → 1.0.0 (version ordering unknown)\n"},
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

// Changed devDependencies from vercel/next.js#103427 (d026d93).
// Filtering to numeric triples would lose the workspace addition.
func TestPackageJSONSpikeNextLintMigration(t *testing.T) {
	const before = `{
  "devDependencies": {
    "@babel/eslint-parser": "7.24.6"
  }
}`
	const after = `{
  "devDependencies": {
    "@next/eslint-plugin-internal": "workspace:*",
    "@typescript-eslint/eslint-plugin": "8.46.0",
    "@typescript-eslint/parser": "8.46.0",
    "eslint-mdx": "3.1.5",
    "oxlint": "1.97.0",
    "oxlint-plugin-eslint": "1.97.0",
    "oxlint-tsgolint": "7.0.2009"
  }
}`
	const want = `devDependencies - @babel/eslint-parser  7.24.6
devDependencies + @next/eslint-plugin-internal  workspace:*
devDependencies + @typescript-eslint/eslint-plugin  8.46.0
devDependencies + @typescript-eslint/parser  8.46.0
devDependencies + eslint-mdx  3.1.5
devDependencies + oxlint  1.97.0
devDependencies + oxlint-plugin-eslint  1.97.0
devDependencies + oxlint-tsgolint  7.0.2009
`
	got, err := comparePackageJSON(before, after)
	if err != nil || got != want {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
}

func TestPackageJSONSpikeRejectsUnsupportedInput(t *testing.T) {
	for _, bad := range []string{
		`{`,
		`null`,
		`{"dependencies":null}`,
		`{"dependencies":{"a":42}}`,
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
// Git capture or the public CLI. Compare strings before trying to order them.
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
		var versions [2]map[string]*string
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
				if version == nil {
					return "", fmt.Errorf("null %s version for %q", section, name)
				}
				names[name] = true
			}
		}
		for _, name := range slices.Sorted(maps.Keys(names)) {
			old, next := versions[0][name], versions[1][name]
			if old != nil && next != nil && *old == *next {
				continue
			}
			marker, values := packageVersionPair(old, next)
			fmt.Fprintf(&out, "%s %s %s  %s\n", section, marker, diffText(name), values)
		}
	}
	return out.String(), nil
}

var exactTriple = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// A missing key differs from a present empty specifier. Only numeric
// triples can use the Go classifier without interpreting npm syntax.
func packageVersionKind(old, next *string) diffKind {
	switch {
	case old == nil:
		return diffAdded
	case next == nil:
		return diffRemoved
	case exactTriple.MatchString(*old) && exactTriple.MatchString(*next):
		return classifyDiff("v"+*old, "v"+*next)
	default:
		return diffUnknown
	}
}

func packageVersionPair(old, next *string) (string, string) {
	display := func(s string) string {
		if s == "" {
			return `""`
		}
		return diffText(s)
	}
	switch packageVersionKind(old, next) {
	case diffAdded:
		return "+", display(*next)
	case diffRemoved:
		return "-", display(*old)
	case diffUpgrade:
		return "↑", *old + " → " + *next
	case diffDowngrade:
		return "↓", *old + " → " + *next
	default:
		return "?", display(*old) + " → " + display(*next) + " (version ordering unknown)"
	}
}
