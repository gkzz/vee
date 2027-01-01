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
		name          string
		entries       []string
		before, after []byte
		builtIn       bool
		deleteFile    bool
		wantExit      int
		wantText      []string
		avoidText     []string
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
		},
		{
			name:      "partial match loss",
			entries:   []string{customManagerEntry(false, "quoted", quotedPattern)},
			before:    []byte("version: \"1\"\nversion: \"1\"\n# SOURCE_LINE_CONFIDENTIAL\n"),
			after:     []byte("version: 1\nversion: \"2\"\n# SOURCE_LINE_CONFIDENTIAL\n"),
			wantExit:  1,
			wantText:  []string{"Comparison incomplete", `custom manager "quoted" (regex)`, `before: "1" × 2`, `after: "2" × 1`},
			avoidText: []string{"changed requirement", "SOURCE_LINE_CONFIDENTIAL"},
		},
		{
			name:      "total match loss",
			entries:   []string{customManagerEntry(false, "quoted", quotedPattern)},
			before:    []byte("version: \"1\"\n# SOURCE_LINE_CONFIDENTIAL\n"),
			after:     []byte("version: 1\n# SOURCE_LINE_CONFIDENTIAL\n"),
			wantExit:  1,
			wantText:  []string{"Comparison incomplete", `custom manager "quoted" (regex)`, `before: "1" × 1`, "after: none"},
			avoidText: []string{"changed requirement", "SOURCE_LINE_CONFIDENTIAL"},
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
				if code := runDiffWithFormat(t.Context(), append(append([]string(nil), args...), "--json"), &jsonOut, &jsonDiag, true); code != tc.wantExit || jsonDiag.Len() != 0 {
					t.Fatalf("JSON exit = %d, want %d, stderr = %q", code, tc.wantExit, jsonDiag.String())
				}
				if strings.Contains(jsonOut.String(), "CONFIDENTIAL_PATTERN_9f31") || strings.Contains(jsonOut.String(), "SOURCE_LINE_CONFIDENTIAL") || strings.Contains(jsonOut.String(), "PRIVATE") {
					t.Fatal("JSON exposed a custom pattern or source line")
				}
				saved, err := report.ReadV6(jsonOut.Bytes())
				if err != nil || saved.Custom == nil || saved.Text() != directText.String() {
					t.Fatalf("JSON replay text differs from direct text: %v", err)
				}
				if saved.Complete != (tc.wantExit == 0) {
					t.Fatalf("report complete = %t, want %t", saved.Complete, tc.wantExit == 0)
				}

				path := fmt.Sprintf("custom-%s.json", strings.ReplaceAll(tc.name, " ", "-"))
				writeFile(t, path, jsonOut.Bytes())
				for _, source := range []string{path, "-"} {
					var stdin, replayText, replayDiag bytes.Buffer
					if source == "-" {
						stdin.Write(jsonOut.Bytes())
					}
					code := runShowWithReader([]string{source}, &stdin, &replayText, &replayDiag, report.ReadV6)
					if code != tc.wantExit || replayDiag.String() != textDiag.String() || replayText.String() != directText.String() {
						t.Errorf("%s replay exit = %d, diagnostics match direct = %t, text equals direct = %t", source, code, replayDiag.String() == textDiag.String(), replayText.String() == directText.String())
					}
					if strings.Contains(replayText.String(), "CONFIDENTIAL_PATTERN_9f31") || strings.Contains(replayText.String(), "SOURCE_LINE_CONFIDENTIAL") || strings.Contains(replayDiag.String(), "PRIVATE") {
						t.Errorf("%s replay exposed a custom pattern or source line", source)
					}
				}
				if tc.name == "empty custom scope" && !strings.Contains(jsonOut.String(), `"customChanges":[]`) {
					t.Fatal("enabled custom scope with no findings did not serialize an empty customChanges array")
				}
				if tc.wantExit != 0 && strings.Contains(directText.String(), "changed requirement") {
					t.Fatal("incomplete comparison printed a total")
				}
			})
		}
	}
}

func v6CustomReportSettings(builtIn bool, entries ...string) string {
	custom := customManagerSettings(entries...)
	if !builtIn {
		return custom
	}
	return `{"managers":{"github-actions":{"step":{"enabled":true}}},` + strings.TrimPrefix(custom, "{")
}
