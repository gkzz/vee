package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/actionrun"
	"github.com/gkzz/vee/internal/adapter/github"
	"github.com/gkzz/vee/internal/report"
)

func TestCustomReportsThroughActionRunner(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("VEE_TEST_BINARY", exe)
	bin := filepath.Join(t.TempDir(), "vee")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexec \"$VEE_TEST_BINARY\" -test.run '^TestV6ActionCommand$' -- vee-v6 \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}

	patternRuntime := "ACTION_PATTERN_RUNTIME_4E91"
	patternSecond := "ACTION_PATTERN_SECOND_7A32"
	patternPartial := "ACTION_PATTERN_PARTIAL_3C80"
	one := customManagerEntryForFile(false, "runtime", "^versions[.]txt$", "(?:"+patternRuntime+"|version: )(?P<version>[0-9]+)")
	overlap := customManagerEntryForFile(false, "second", "^versions[.]txt$", "(?:"+patternSecond+"|version: )(?P<version>[0-9]+)")
	failing := customManagerEntryForFile(false, "partial", "^versions[.]txt$", "(?:"+patternPartial+"|version: )(?P<version>[0-9]*)")
	cases := []struct {
		name, settings, before, after string
		wantCustom, wantDiagnostics   int
		wantWarnings                  int
		wantComplete                  bool
		wantSummary, wantNames        []string
		wantDiagnosticName            string
		wantDiagnosticReason          string
		builtIn                       bool
	}{
		{name: "enabled-empty", wantNames: []string{"runtime"}, settings: customManagerSettings(one), before: "version: 1\n", after: "version: 1\n# changed\n", wantComplete: true, wantSummary: []string{"No changes detected", "Enabled checks:"}},
		{name: "no-custom-scope", settings: `{"managers":{"github-actions":{"step":{"enabled":true}}}}`, before: "version: 1\n", after: "version: 2\n", wantComplete: true, wantSummary: []string{"No changes detected", "Enabled checks:"}},
		{name: "custom-only", wantNames: []string{"runtime"}, settings: customManagerSettings(one), before: "version: 1\n", after: "version: 2\n", wantCustom: 1, wantComplete: true, wantSummary: []string{`custom manager "runtime" (regex)`, `before: "1" × 1`, `after: "2" × 1`, "custom manager result"}},
		{name: "overlapping-rules", wantNames: []string{"runtime", "second"}, settings: customManagerSettings(overlap, one), before: "version: 1\n", after: "version: 2\n", wantCustom: 2, wantComplete: true, wantSummary: []string{`custom manager "runtime" (regex)`, `custom manager "second" (regex)`}},
		{name: "overlap-one-rule-fails", wantNames: []string{"partial", "runtime"}, settings: customManagerSettings(one, failing), before: "version: 1\n", after: "version: 2\nversion: PRIVATE_SOURCE_LINE_7821\n", wantCustom: 1, wantDiagnostics: 1, wantDiagnosticName: "partial", wantDiagnosticReason: "empty or unmatched version capture", wantSummary: []string{`custom manager "runtime" (regex)`, "Comparison incomplete"}},
		{name: "match-loss", wantNames: []string{"runtime"}, settings: customManagerSettings(one), before: "version: 1\nversion: 1\n", after: "version: 2\n", wantCustom: 1, wantDiagnostics: 1, wantWarnings: 1, wantDiagnosticName: "runtime", wantDiagnosticReason: "possible match loss", wantSummary: []string{`before: "1" × 2`, `after: "2" × 1`, "Comparison incomplete"}},
		{name: "mixed-built-in", wantNames: []string{"runtime"}, settings: strings.TrimSuffix(customManagerSettings(one), "}") + `, "managers":{"github-actions":{"step":{"enabled":true}}}}`, before: "version: 1\n", after: "version: 2\n", wantCustom: 1, wantComplete: true, builtIn: true, wantSummary: []string{`custom manager "runtime" (regex)`, `job "test" action "org/action"`, "changed requirement", "custom manager result"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			initTestRepository(t)
			writeFile(t, ".veerc.json", []byte(tc.settings))
			writeFile(t, "versions.txt", []byte(tc.before))
			if tc.builtIn {
				if err := os.MkdirAll(".github/workflows", 0700); err != nil {
					t.Fatal(err)
				}
				writeFile(t, ".github/workflows/ci.yml", []byte("jobs:\n  test:\n    steps:\n      - uses: org/action@v1\n"))
			}
			testGit(t, "add", ".")
			commitRevision(t, "custom baseline")
			base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
			writeFile(t, "versions.txt", []byte(tc.after))
			if tc.builtIn {
				writeFile(t, ".github/workflows/ci.yml", []byte("jobs:\n  test:\n    steps:\n      - uses: org/action@v2\n"))
			}
			testGit(t, "add", ".")

			var direct, directErr bytes.Buffer
			status := 0
			if !tc.wantComplete {
				status = 1
			}
			code := runDiffWithFormat(t.Context(), []string{"--staged", "--config-path", ".veerc.json"}, &direct, &directErr, true)
			if code != status {
				t.Fatalf("staged status %d, want %d; stderr %s", code, status, directErr.String())
			}
			commitRevision(t, "custom update")
			head := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
			var log, stderr, replay bytes.Buffer
			result, err := actionrun.Run(t.Context(), actionrun.Config{BaseSHA: base, HeadSHA: head, VeePath: bin, ScratchDir: t.TempDir(), Replay: &replay, ConfigPath: ".veerc.json"}, &log, &stderr)
			if err != nil || result.DiffStatus != status || result.ShowStatus != status {
				t.Fatalf("runner diff=%d show=%d, want %d (error %v)", result.DiffStatus, result.ShowStatus, status, err)
			}
			if replay.String() != direct.String() || stderr.String() != directErr.String() || !strings.Contains(log.String(), replay.String()) {
				t.Fatalf("Action runner differed from staged output; stderr=%q direct stderr=%q", stderr.String(), directErr.String())
			}
			data, err := os.ReadFile(result.ReportPath)
			if err != nil {
				t.Fatal(err)
			}
			saved, err := report.ReadV6(data)
			if err != nil {
				t.Fatal(err)
			}
			wantBuiltIn := 0
			if tc.builtIn {
				wantBuiltIn = 1
			}
			customEnabled := len(tc.wantNames) > 0
			if saved.Replay == nil || !slices.Equal(saved.Replay.CustomNames, tc.wantNames) || slices.Contains(saved.Replay.Enabled, "custom.regex") != customEnabled {
				t.Fatalf("saved scope = %+v, want custom managers %v", saved.Replay, tc.wantNames)
			}
			// Until the coordinated cutover, only the candidate reader accepts v6.
			if github.ReadSavedReport(result.ReportPath) != nil {
				t.Fatal("public reader unexpectedly accepted candidate v6")
			}
			if saved.Complete != tc.wantComplete || len(saved.Changes) != wantBuiltIn || len(saved.Diagnostics) != tc.wantDiagnostics {
				t.Fatalf("report custom=%v built-in=%d complete=%t diagnostics=%d staged=%s stderr=%s", saved.Custom, len(saved.Changes), saved.Complete, len(saved.Diagnostics), direct.String(), directErr.String())
			}
			if customEnabled && (saved.Custom == nil || len(saved.Custom.Changes) != tc.wantCustom) {
				t.Fatalf("custom scope/results = %+v, want enabled with %d changes", saved.Custom, tc.wantCustom)
			}
			if tc.name == "overlap-one-rule-fails" {
				if got := saved.Custom.Changes[0]; got.Name != "runtime" || got.Path != "versions.txt" || got.Before["1"] != 1 || got.After["2"] != 1 {
					t.Fatalf("#409 independent runtime finding = %+v", got)
				}
			}
			if tc.wantDiagnostics == 1 {
				d := saved.Diagnostics[0]
				wantMessage := "custom manager \"" + tc.wantDiagnosticName + "\": " + tc.wantDiagnosticReason
				if d.PackageFile != "versions.txt" || d.Code != "customManagerIncomplete" || d.Message != wantMessage ||
					d.Context == nil || d.Context.Check != "custom.regex" || d.Context.CustomName != tc.wantDiagnosticName || d.Context.CustomReason != tc.wantDiagnosticReason {
					t.Fatalf("diagnostic = %+v, want file/code/name/reason %q/%q/%q/%q", d, "versions.txt", "customManagerIncomplete", tc.wantDiagnosticName, tc.wantDiagnosticReason)
				}
				if !strings.Contains(stderr.String(), "versions.txt: "+wantMessage) {
					t.Errorf("Action stderr missing structured diagnostic: %s", stderr.String())
				}
			}
			if !customEnabled && saved.Custom != nil {
				t.Fatalf("customChanges present without custom scope: %+v", saved.Custom)
			}
			replayText := replay.String()
			target := filepath.Join(t.TempDir(), "summary.md")
			if err := github.AppendDependencySummary(target, strings.NewReader(replayText), status != 0, &saved, ""); err != nil {
				t.Fatal(err)
			}
			markdown, err := os.ReadFile(target)
			summary := string(markdown)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.wantSummary {
				if !strings.Contains(summary, want) {
					t.Errorf("summary missing %q: %s", want, summary)
				}
			}
			const warning = "warning: possible match loss"
			for label, output := range map[string]string{"replay": replayText, "summary": summary} {
				if got := strings.Count(output, warning); got != tc.wantWarnings {
					t.Errorf("%s has %d match-loss warnings, want %d: %s", label, got, tc.wantWarnings, output)
				}
			}
			if tc.wantWarnings == 1 {
				for label, tc := range map[string]struct {
					text, indent string
				}{
					"replay":  {replayText, "    "},
					"summary": {summary, "        "},
				} {
					adjacent := tc.indent + `after: "2" × 1` + "\n" + tc.indent + warning + "\n"
					if !strings.Contains(tc.text, adjacent) {
						t.Errorf("%s warning is not adjacent to its custom finding: %s", label, tc.text)
					}
				}
			}
			for label, output := range map[string]string{"report": string(data), "staged output": direct.String(), "Action log": log.String(), "diagnostics": stderr.String(), "summary": summary} {
				if strings.Contains(output, "PRIVATE_SOURCE_LINE_7821") || strings.Contains(output, patternRuntime) || strings.Contains(output, patternSecond) || strings.Contains(output, patternPartial) {
					t.Errorf("%s exposed source text or the match pattern", label)
				}
			}
			if status != 0 {
				if strings.Contains(summary, "custom manager result") || strings.Contains(summary, "changed requirement") {
					t.Errorf("incomplete summary exposed totals: %s", summary)
				}
				if !strings.Contains(stderr.String(), "versions.txt: custom manager") {
					t.Errorf("missing custom diagnostic: %s", stderr.String())
				}
			}
		})
	}
}
