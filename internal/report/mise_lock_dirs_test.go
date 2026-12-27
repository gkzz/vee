package report

import (
	"slices"
	"strings"
	"testing"
)

func v4Report(dirs, pairs, diagnostics string, complete bool) string {
	state := "true"
	if !complete {
		state = "false"
	}
	return `{"schemaVersion":4,"complete":` + state + `,"changes":[],"diagnostics":[` + diagnostics + `],"miseLockDirs":[` + dirs + `],"misePairs":[` + pairs + `]}`
}

func TestValidMiseLockDir(t *testing.T) {
	for _, tc := range []struct {
		path string
		want bool
	}{
		{".config/flutter", true},
		{"a/b", true},
		{"", false},
		{".", false},
		{"-mise", false},
		{"../mise", false},
		{"a/../mise", false},
		{"a//mise", false},
		{"a/./mise", false},
		{"/mise", false},
		{"a\\mise", false},
		{"a:misE", false},
		{"a\nmise", false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			if got := ValidMiseLockDir(tc.path); got != tc.want {
				t.Fatalf("ValidMiseLockDir(%q) = %t, want %t", tc.path, got, tc.want)
			}
		})
	}
}

func TestReadJSONV4SelectedMiseDirectories(t *testing.T) {
	const update = `{"name":"node","requested":{"before":"22","after":"23","changed":true},"locked":{"before":"22.1","after":"23.1","changed":true}}`
	const pair = `{"lockPath":".config/flutter/mise.lock","configPaths":[".config/flutter/mise.toml"],"status":"available","updates":[` + update + `]}`
	const missing = `{"packageFile":"typo","code":"miseLockDirectoryMissing","message":"selected directory not found"}`
	for name, input := range map[string]string{
		"empty results keep scope": v4Report(`".config/flutter",".config/node"`, "", "", true),
		"nested pair":              v4Report(`".config/flutter"`, pair, "", true),
		"missing selected dir":     v4Report(`"typo"`, "", missing, false),
	} {
		t.Run(name, func(t *testing.T) {
			r, err := ReadJSON([]byte(input))
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := r.JSON()
			if err != nil {
				t.Fatal(err)
			}
			roundTrip, err := ReadJSON([]byte(encoded))
			if err != nil || strings.Join(roundTrip.MiseLockDirs, ",") != strings.Join(r.MiseLockDirs, ",") {
				t.Fatalf("round trip scope %v, %v: %s", roundTrip.MiseLockDirs, err, encoded)
			}
		})
	}
}

func TestReadJSONV4AllowsThreeConfigCandidates(t *testing.T) {
	const pair = `{"lockPath":".config/mise/mise.lock","configPaths":[".config/mise/.mise.toml",".config/mise/config.toml",".config/mise/mise.toml"],"status":"incomplete","updates":[]}`
	const issue = `{"packageFile":".config/mise/mise.lock","code":"miseLockIncomplete","message":"ambiguous owners"}`
	if _, err := ReadJSON([]byte(v4Report(`".config/mise"`, pair, issue, false))); err != nil {
		t.Fatal(err)
	}
}

func TestReadJSONV4RejectsInvalidScopeAndPairs(t *testing.T) {
	valid := v4Report(`".config/flutter"`, "", "", true)
	for name, input := range map[string]string{
		"missing dirs":                        strings.Replace(valid, `,"miseLockDirs":[".config/flutter"]`, "", 1),
		"empty dirs":                          v4Report("", "", "", true),
		"null dirs":                           strings.Replace(valid, `"miseLockDirs":[".config/flutter"]`, `"miseLockDirs":null`, 1),
		"unsorted dirs":                       v4Report(`"z","a"`, "", "", true),
		"duplicate dirs":                      v4Report(`"a","a"`, "", "", true),
		"unsafe dirs":                         v4Report(`"../a"`, "", "", true),
		"unselected lock path":                v4Report(`".config/flutter"`, strings.Replace(`{"lockPath":"a/mise.lock","configPaths":["a/mise.toml"],"status":"available","updates":[]}`, "a/", "b/", 2), "", true),
		"missing dir diagnostic not selected": v4Report(`".config/flutter"`, "", `{"packageFile":"typo","code":"miseLockDirectoryMissing","message":"missing"}`, false),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ReadJSON([]byte(input)); err == nil {
				t.Fatalf("accepted %s", input)
			}
		})
	}
}

func TestEmptyV4JSONAndTextPreserveScope(t *testing.T) {
	r := Report{SchemaVersion: 4, Complete: true, Changes: []Change{}, Diagnostics: []Diagnostic{}, MiseLockDirs: []string{".config/flutter", "env,blue"}, MisePairs: []MisePair{}}
	data, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(data, `"miseLockDirs":[".config/flutter","env,blue"]`) || !strings.Contains(data, `"misePairs":[]`) {
		t.Fatalf("scope missing in JSON: %s", data)
	}
	got, err := ReadJSON([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	const want = `Selected mise lock directories: ".config/flutter", "env,blue"
No dependency changes.
`
	if text := got.Text(); text != want {
		t.Fatalf("got %q, want %q", text, want)
	}
}

func TestV4MissingDirectoryConflictsWithRecordedPaths(t *testing.T) {
	const pair = `{"lockPath":"apps/web/mise.lock","configPaths":["apps/web/mise.toml"],"status":"available","updates":[]}`
	const change = `{"manager":"gomod","packageFile":"apps/web/go.mod","depName":"example.org/lib","before":null,"after":{"depType":"require","value":"v1.0.0"},"changeType":"added","versionChange":null}`
	for _, tc := range []struct {
		name, missing, pair, change string
		valid                       bool
	}{
		{"same directory", "apps/web", pair, "", false},
		{"parent directory", "apps", pair, "", false},
		{"ordinary change", "apps/web", "", change, false},
		{"similar prefix", "apps/w", pair, change, true},
		{"independent directory", "other", pair, change, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dirs := []string{"apps/web"}
			if tc.missing != "apps/web" {
				dirs = append(dirs, tc.missing)
				slices.Sort(dirs)
			}
			diag := `{"packageFile":"` + tc.missing + `","code":"miseLockDirectoryMissing","message":"missing"}`
			data := v4Report(`"`+strings.Join(dirs, `","`)+`"`, tc.pair, diag, false)
			data = strings.Replace(data, `"changes":[]`, `"changes":[`+tc.change+`]`, 1)
			if _, err := ReadJSON([]byte(data)); (err == nil) != tc.valid {
				t.Fatalf("valid=%t, got %v", tc.valid, err)
			}
		})
	}
}

func TestV4MissingDirectoryAndDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		missing, path, code string
		valid               bool
	}{
		{"apps", "apps/web/go.mod", "nonRegularManifest", false},
		{"apps/web", "apps/web/package.json", "nonRegularManifest", false},
		{"apps", "apps/web/go.mod", "moduleIdentityChanged", false},
		{"apps", "apps/web/go.mod", "ambiguousManifestMove", false},
		{"apps", "apps/web/mise.toml", "unsupportedMiseDeclaration", false},
		{"apps", "apps/web/mise.toml", "unsupportedMiseMinVersion", false},
		{"apps", "apps/web", "miseLockDirectoryMissing", true},
		{"apps/web", "apps/web-api/go.mod", "nonRegularManifest", true},
		{"apps", "other/go.mod", "nonRegularManifest", true},
		{"apps", "apps/web/go.mod", "future", true},
		{"apps", "apps/web/go.mod", "manifestAbsenceUnverified", true},
	} {
		t.Run(tc.code+"/"+tc.path, func(t *testing.T) {
			missing := `{"packageFile":"` + tc.missing + `","code":"miseLockDirectoryMissing","message":"missing"}`
			other := `{"packageFile":"` + tc.path + `","code":"` + tc.code + `","message":"other"}`
			for _, diagnostics := range []string{missing + "," + other, other + "," + missing} {
				data := v4Report(`"apps","apps/web"`, "", diagnostics, false)
				if _, err := ReadJSON([]byte(data)); (err == nil) != tc.valid {
					t.Fatalf("valid=%t, got %v", tc.valid, err)
				}
			}
		})
	}
}
