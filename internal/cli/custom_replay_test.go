package cli

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/report"
)

func TestV6CustomReportOutputReplayParity(t *testing.T) {
	const (
		standardPattern = `version: (?P<version>[0-9]+)`
		quotedPattern   = `version: "(?P<version>[0-9]+)"`
		privatePattern  = `CONFIDENTIAL_PATTERN_9f31 version: (?P<version>[0-9]+)`
	)
	cases := []struct {
		name           string
		entries        []string
		before, after  []byte
		builtIn        bool
		deleteFile     bool
		wantExit       int
		wantWarnings   int
		wantText       []string
		avoidText      []string
		wantDiagnostic *customDiagnosticExpectation
	}{
		{
			name:      "empty custom scope",
			entries:   []string{customManagerEntry(false, "versions", standardPattern)},
			before:    []byte("release: one\n# SOURCE_LINE_CONFIDENTIAL\n"),
			after:     []byte("release: two\n# SOURCE_LINE_CONFIDENTIAL\n"),
			wantText:  []string{"Enabled checks:", "No dependency changes."},
			avoidText: []string{"custom manager result", "1 custom manager result"},
		},
		{
			name:      "custom only",
			entries:   []string{customManagerEntry(false, "versions", privatePattern)},
			before:    []byte("CONFIDENTIAL_PATTERN_9f31 version: 1\n# SOURCE_LINE_CONFIDENTIAL\n"),
			after:     []byte("CONFIDENTIAL_PATTERN_9f31 version: 2\n# SOURCE_LINE_CONFIDENTIAL\n"),
			wantText:  []string{`custom manager "versions" (regex)`, `before: "1" × 1`, `after: "2" × 1`, "1 custom manager result"},
			avoidText: []string{"CONFIDENTIAL_PATTERN_9f31", "SOURCE_LINE_CONFIDENTIAL"},
		},
		{
			name:      "mixed built-in and custom",
			entries:   []string{customManagerEntry(false, "versions", standardPattern)},
			before:    []byte("jobs:\n  ci:\n    steps:\n      - uses: actions/checkout@v1\nversion: 1\n# SOURCE_LINE_CONFIDENTIAL\n"),
			after:     []byte("jobs:\n  ci:\n    steps:\n      - uses: actions/checkout@v2\nversion: 2\n# SOURCE_LINE_CONFIDENTIAL\n"),
			builtIn:   true,
			wantText:  []string{`custom manager "versions" (regex)`, "actions/checkout", "example.org/lib", `before: "1" × 1`, `after: "2" × 1`},
			avoidText: []string{"CONFIDENTIAL_PATTERN_9f31", "SOURCE_LINE_CONFIDENTIAL"},
		},
		{
			name: "overlapping custom rules",
			entries: []string{
				customManagerEntry(false, "alpha", standardPattern),
				customManagerEntry(false, "beta", standardPattern),
			},
			before:    []byte("version: 1\n# SOURCE_LINE_CONFIDENTIAL\n"),
			after:     []byte("version: 2\n# SOURCE_LINE_CONFIDENTIAL\n"),
			wantText:  []string{`custom manager "alpha" (regex)`, `custom manager "beta" (regex)`, "2 custom manager results"},
			avoidText: []string{"CONFIDENTIAL_PATTERN_9f31", "SOURCE_LINE_CONFIDENTIAL"},
		},
		{
			name: "one overlapping rule fails as in 409",
			entries: []string{
				customManagerEntry(false, "numeric", standardPattern),
				customManagerEntry(false, "partial", `version: (?P<version>[0-9]*)`),
			},
			before:    []byte("version: 1\n# SOURCE_LINE_CONFIDENTIAL\n"),
			after:     []byte("version: 2\nversion: PRIVATE\n# SOURCE_LINE_CONFIDENTIAL\n"),
			wantExit:  1,
			wantText:  []string{"Comparison incomplete", `custom manager "numeric" (regex)`, `after: "2" × 1`},
			avoidText: []string{"custom manager \"partial\" (regex)", "custom manager result", "changed requirement", "PRIVATE", "SOURCE_LINE_CONFIDENTIAL"},
			wantDiagnostic: &customDiagnosticExpectation{
				code: "customManagerIncomplete", path: ".github/workflows/ci.yml", name: "partial",
				reason: "empty or unmatched version capture",
				stderr: ".github/workflows/ci.yml: custom manager \"partial\": empty or unmatched version capture\n",
			},
		},
		{
			name: "incomplete custom failure preserves independent built-in finding",
			entries: []string{
				customManagerEntry(false, "numeric", standardPattern),
				customManagerEntry(false, "partial", `version: (?P<version>[0-9]*)`),
			},
			before:    []byte("jobs:\n  ci:\n    steps:\n      - uses: actions/checkout@v1\nversion: 1\n# SOURCE_LINE_CONFIDENTIAL\n"),
			after:     []byte("jobs:\n  ci:\n    steps:\n      - uses: actions/checkout@v2\nversion: 2\nversion: PRIVATE\n# SOURCE_LINE_CONFIDENTIAL\n"),
			builtIn:   true,
			wantExit:  1,
			wantText:  []string{"Comparison incomplete", "actions/checkout", `custom manager "numeric" (regex)`, `after: "2" × 1`},
			avoidText: []string{"custom manager \"partial\" (regex)", "custom manager result", "changed requirement", "PRIVATE", "SOURCE_LINE_CONFIDENTIAL"},
			wantDiagnostic: &customDiagnosticExpectation{
				code: "customManagerIncomplete", path: ".github/workflows/ci.yml", name: "partial",
				reason: "empty or unmatched version capture",
				stderr: ".github/workflows/ci.yml: custom manager \"partial\": empty or unmatched version capture\n",
			},
		},
		{
			name:         "partial match loss",
			entries:      []string{customManagerEntry(false, "quoted", quotedPattern)},
			before:       []byte("version: \"1\"\nversion: \"1\"\n# SOURCE_LINE_CONFIDENTIAL\n"),
			after:        []byte("version: 1\nversion: \"2\"\n# SOURCE_LINE_CONFIDENTIAL\n"),
			wantExit:     1,
			wantWarnings: 1,
			wantText:     []string{"Comparison incomplete", `custom manager "quoted" (regex)`, `before: "1" × 2`, `after: "2" × 1`},
			avoidText:    []string{"changed requirement", "SOURCE_LINE_CONFIDENTIAL"},
			wantDiagnostic: &customDiagnosticExpectation{
				code: "customManagerIncomplete", path: ".github/workflows/ci.yml", name: "quoted",
				reason: "possible match loss",
				stderr: ".github/workflows/ci.yml: custom manager \"quoted\": possible match loss\n",
			},
		},
		{
			name:         "total match loss",
			entries:      []string{customManagerEntry(false, "quoted", quotedPattern)},
			before:       []byte("version: \"1\"\n# SOURCE_LINE_CONFIDENTIAL\n"),
			after:        []byte("version: 1\n# SOURCE_LINE_CONFIDENTIAL\n"),
			wantExit:     1,
			wantWarnings: 1,
			wantText:     []string{"Comparison incomplete", `custom manager "quoted" (regex)`, `before: "1" × 1`, "after: none"},
			avoidText:    []string{"changed requirement", "SOURCE_LINE_CONFIDENTIAL"},
			wantDiagnostic: &customDiagnosticExpectation{
				code: "customManagerIncomplete", path: ".github/workflows/ci.yml", name: "quoted",
				reason: "possible match loss",
				stderr: ".github/workflows/ci.yml: custom manager \"quoted\": possible match loss\n",
			},
		},
		{
			name:    "file deletion",
			entries: []string{customManagerEntry(false, "quoted", quotedPattern)},
			before:  []byte("version: \"1\"\n# SOURCE_LINE_CONFIDENTIAL\n"),
			after:   []byte(""), deleteFile: true,
			wantText:  []string{`custom manager "quoted" (regex)`, `before: "1" × 1`, "after: none"},
			avoidText: []string{"Comparison incomplete", "SOURCE_LINE_CONFIDENTIAL"},
		},
		{
			name:      "match limit exceeded",
			entries:   []string{customManagerEntry(false, "versions", standardPattern)},
			before:    []byte("version: 1\n"),
			after:     []byte(strings.Repeat("version: 2\n", 10001)),
			wantExit:  1,
			wantText:  []string{"Comparison incomplete"},
			avoidText: []string{"changed requirement", "custom manager result"},
			wantDiagnostic: &customDiagnosticExpectation{
				code: "customManagerIncomplete", path: ".github/workflows/ci.yml", name: "versions",
				reason: "match limit exceeded",
				stderr: ".github/workflows/ci.yml: custom manager \"versions\": match limit exceeded\n",
			},
		},
	}

	for _, mode := range []string{"staged", "revision"} {
		for _, tc := range cases {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				settings := v6CustomReportSettings(tc.builtIn, tc.entries...)
				args := prepareV6CustomDiff(t, mode, settings, settings, tc.before, tc.after)
				if tc.deleteFile {
					testGit(t, "rm", "-f", ".github/workflows/ci.yml")
					if mode == "revision" {
						commitRevision(t, "delete workflow file")
					}
				}
				if tc.builtIn {
					writeFile(t, "go.mod", []byte("module example.org/app\n\ngo 1.26\n\nrequire example.org/lib v1.0.0\n"))
					testGit(t, "add", "go.mod")
					if mode == "revision" {
						commitRevision(t, "add built-in finding")
					}
				}

				var directText, textDiag bytes.Buffer
				if code := runDiffWithFormat(t.Context(), args, &directText, &textDiag, true); code != tc.wantExit {
					t.Fatalf("text exit = %d, want %d, stderr = %q", code, tc.wantExit, textDiag.String())
				}
				if tc.wantDiagnostic == nil && textDiag.Len() != 0 || tc.wantDiagnostic != nil && textDiag.String() != tc.wantDiagnostic.stderr {
					t.Fatalf("direct stderr = %q, want %q", textDiag.String(), expectedStderr(tc.wantDiagnostic))
				}
				if count := strings.Count(directText.String(), "warning: possible match loss"); count != tc.wantWarnings {
					t.Errorf("direct text has %d possible match loss warnings, want %d", count, tc.wantWarnings)
				}
				for _, want := range tc.wantText {
					if !strings.Contains(directText.String(), want) {
						t.Errorf("direct text missing %q", want)
					}
				}
				for _, avoid := range tc.avoidText {
					if strings.Contains(directText.String(), avoid) {
						t.Errorf("direct text contains private or unexpected %q", avoid)
					}
				}

				var jsonOut, jsonDiag bytes.Buffer
				if code := runDiffWithFormat(t.Context(), append(append([]string(nil), args...), "--json"), &jsonOut, &jsonDiag, true); code != tc.wantExit || jsonDiag.String() != "" {
					t.Fatalf("JSON exit = %d, want %d, stderr = %q", code, tc.wantExit, jsonDiag.String())
				}
				saved, err := report.ReadV6(jsonOut.Bytes())
				if err != nil || saved.Custom == nil || saved.Text() != directText.String() {
					t.Fatalf("JSON replay text differs from direct text: %v", err)
				}
				if saved.Complete != (tc.wantExit == 0) {
					t.Fatalf("report complete = %t, want %t", saved.Complete, tc.wantExit == 0)
				}
				if tc.wantDiagnostic == nil {
					if len(saved.Diagnostics) != 0 {
						t.Fatalf("unexpected diagnostics: %#v", saved.Diagnostics)
					}
				} else {
					if len(saved.Diagnostics) != 1 {
						t.Fatalf("diagnostic count = %d, want 1", len(saved.Diagnostics))
					}
					diagnostic := saved.Diagnostics[0]
					if diagnostic.Code != tc.wantDiagnostic.code || diagnostic.PackageFile != tc.wantDiagnostic.path || diagnostic.Context == nil || diagnostic.Context.CustomName != tc.wantDiagnostic.name || diagnostic.Context.CustomReason != tc.wantDiagnostic.reason {
						t.Fatalf("diagnostic identity = %#v, want code %q, path %q, name %q and reason %q", diagnostic, tc.wantDiagnostic.code, tc.wantDiagnostic.path, tc.wantDiagnostic.name, tc.wantDiagnostic.reason)
					}
				}

				path := fmt.Sprintf("custom-%s.json", strings.ReplaceAll(tc.name, " ", "-"))
				writeFile(t, path, jsonOut.Bytes())
				outputs := map[string]string{
					"direct stdout": directText.String(),
					"direct stderr": textDiag.String(),
					"JSON stdout":   jsonOut.String(),
					"JSON stderr":   jsonDiag.String(),
				}
				for _, source := range []string{path, "-"} {
					var stdin, replayText, replayDiag bytes.Buffer
					if source == "-" {
						stdin.Write(jsonOut.Bytes())
					}
					code := runShowWithReader([]string{source}, &stdin, &replayText, &replayDiag, report.ReadV6)
					if code != tc.wantExit || replayDiag.String() != expectedStderr(tc.wantDiagnostic) || replayText.String() != directText.String() {
						t.Errorf("%s replay exit = %d, diagnostics match direct = %t, text equals direct = %t", source, code, replayDiag.String() == textDiag.String(), replayText.String() == directText.String())
					}
					if count := strings.Count(replayText.String(), "warning: possible match loss"); count != tc.wantWarnings {
						t.Errorf("%s replay has %d possible match loss warnings, want %d", source, count, tc.wantWarnings)
					}
					outputs[source+" stdout"] = replayText.String()
					outputs[source+" stderr"] = replayDiag.String()
				}
				assertCustomReportPrivate(t, outputs)
				if tc.name == "empty custom scope" && !strings.Contains(jsonOut.String(), `"customChanges":[]`) {
					t.Fatal("enabled custom scope with no findings did not serialize an empty customChanges array")
				}
				if tc.wantExit != 0 {
					for label, output := range outputs {
						if hasCustomReportTotal(output) {
							t.Errorf("incomplete %s contains a custom manager result or changed requirement total", label)
						}
					}
				}
			})
		}
	}
}

type customDiagnosticExpectation struct {
	code, path, name, reason, stderr string
}

func expectedStderr(want *customDiagnosticExpectation) string {
	if want == nil {
		return ""
	}
	return want.stderr
}

func assertCustomReportPrivate(t *testing.T, outputs map[string]string) {
	t.Helper()
	for label, output := range outputs {
		for _, marker := range []string{"CONFIDENTIAL_PATTERN_9f31", "SOURCE_LINE_CONFIDENTIAL", "PRIVATE"} {
			if strings.Contains(output, marker) {
				t.Errorf("%s exposed private marker %q", label, marker)
			}
		}
	}
}

func hasCustomReportTotal(output string) bool {
	return strings.Contains(output, "custom manager result") || strings.Contains(output, "changed requirement")
}

func v6CustomReportSettings(builtIn bool, entries ...string) string {
	custom := customManagerSettings(entries...)
	if !builtIn {
		return custom
	}
	return `{"managers":{"github-actions":{"step":{"enabled":true}}},` + strings.TrimPrefix(custom, "{")
}
