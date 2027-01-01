package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
)

const customManagerPattern = `uses:[ \t]+jdx/mise-action@[^\s]+[ \t]*\r?\n[ \t]+with:[ \t]*\r?\n[ \t]+version:[ \t]*"(?P<version>[0-9]+\.[0-9]+\.[0-9]+)"`

func customManagerEntry(explicit bool, name, pattern string) string {
	return customManagerEntryForFile(explicit, name, `^\.github/workflows/ci\.ya?ml$`, pattern)
}

func customManagerEntryForFile(explicit bool, name, filePattern, pattern string) string {
	typeField := ""
	if explicit {
		typeField = `,"customType":"regex"`
	}
	encoded, err := json.Marshal(pattern)
	if err != nil {
		panic(err)
	}
	filePatternJSON, err := json.Marshal(filePattern)
	if err != nil {
		panic(err)
	}
	return `{"name":"` + name + `"` + typeField + `,"filePattern":` + string(filePatternJSON) + `,"matchPattern":` + string(encoded) + `}`
}

func customManagerSettings(entries ...string) string {
	return `{"customManagers":[` + strings.Join(entries, ",") + `]}`
}

func customManagerWorkflow(actionVersion, managerVersion string) []byte {
	return []byte(strings.Join([]string{
		"jobs:", "  lint:", "    steps:",
		"      - uses: actions/github-script@" + actionVersion,
		"      - uses: jdx/mise-action@v1.0.0", "        with:", "          version: \"" + managerVersion + "\"",
		"      - uses: jdx/mise-action@v1.0.0", "        with:", "          version: \"" + managerVersion + "\"",
		"      - uses: actions/setup-go@v6", "        with:", "          go-version: \"1.27.0\"",
	}, "\r\n") + "\r\n")
}

func prepareCustomManagerSnapshots(t testing.TB, mode, settings string, before, after []byte) []string {
	t.Helper()
	initTestRepository(t)
	if err := os.MkdirAll(".github/workflows", 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, ".veerc.json", []byte(settings))
	writeFile(t, ".github/workflows/ci.yml", before)
	testGit(t, "add", ".")
	commitRevision(t, "custom manager baseline")
	base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
	if after != nil {
		writeFile(t, ".github/workflows/ci.yml", after)
		testGit(t, "add", ".")
		if mode == "revision" {
			commitRevision(t, "custom manager update")
		}
	}
	if mode == "revision" {
		return []string{"diff", base + "...HEAD", "--config"}
	}
	return []string{"diff", "--staged", "--config"}
}

func runCustomManagerDiff(t testing.TB, args ...string) (int, string, string) {
	t.Helper()
	var out, diag bytes.Buffer
	code := Run(t.Context(), args, &out, &diag)
	return code, out.String(), diag.String()
}

func TestCustomManagerSnapshotReplay(t *testing.T) {
	for _, mode := range []string{"staged", "revision"} {
		for _, explicit := range []bool{false, true} {
			form := "implicit"
			if explicit {
				form = "explicit"
			}
			t.Run(mode+"/"+form, func(t *testing.T) {
				settings := customManagerSettings(customManagerEntry(explicit, "mise-cli", customManagerPattern))
				args := prepareCustomManagerSnapshots(t, mode, settings, customManagerWorkflow("v8.0.0", "2026.12.6"), customManagerWorkflow("v9.0.0", "2026.12.7"))
				// An unstaged or post-HEAD edit must not replace baseline settings.
				writeFile(t, ".veerc.json", []byte(customManagerSettings(customManagerEntry(true, "worktree-only", `unrelated: (?P<version>[0-9]+\.[0-9]+\.[0-9]+)`))))
				args = append(args, "--github-actions")
				code, out, diag := runCustomManagerDiff(t, args...)
				if code != 0 || diag != "" {
					t.Fatalf("exit %d stdout %q stderr %q", code, out, diag)
				}
				for _, want := range []string{`custom manager "mise-cli" (regex)`, `before: "2026.12.6" × 2`, `after: "2026.12.7" × 2`, `job "lint" action "actions/github-script"`, "1 changed requirement"} {
					if !strings.Contains(out, want) {
						t.Errorf("missing %q in output:\n%s", want, out)
					}
				}
				if strings.Contains(out, "1.27.0") || strings.Contains(out, `custom manager "worktree-only"`) {
					t.Fatalf("unexpected Go capture or worktree settings: %s", out)
				}
			})
		}
	}
}

func TestCustomManagerOrderAndOverlappingCheckParity(t *testing.T) {
	for _, mode := range []string{"staged", "revision"} {
		t.Run(mode, func(t *testing.T) {
			var outputs []string
			for _, entries := range [][]string{
				{customManagerEntry(false, "alpha", customManagerPattern), customManagerEntry(true, "beta", customManagerPattern)},
				{customManagerEntry(true, "beta", customManagerPattern), customManagerEntry(false, "alpha", customManagerPattern)},
			} {
				args := prepareCustomManagerSnapshots(t, mode, customManagerSettings(entries...), customManagerWorkflow("v8.0.0", "2026.12.6"), customManagerWorkflow("v9.0.0", "2026.12.7"))
				args = append(args, "--github-actions")
				code, out, diag := runCustomManagerDiff(t, args...)
				if code != 0 || diag != "" {
					t.Fatalf("exit %d stdout %q stderr %q", code, out, diag)
				}
				outputs = append(outputs, out)
				for _, want := range []string{`custom manager "alpha" (regex)`, `custom manager "beta" (regex)`, `job "lint" action "actions/github-script"`} {
					if !strings.Contains(out, want) {
						t.Errorf("missing %q:\n%s", want, out)
					}
				}
			}
			if outputs[0] != outputs[1] {
				t.Fatalf("manager order changed output:\n%s\n--- reversed ---\n%s", outputs[0], outputs[1])
			}
		})
	}
}

func TestCustomManagerPartialMatchLoss(t *testing.T) {
	settings := customManagerSettings(customManagerEntry(false, "quoted", `version: "(?P<version>[0-9]+)"`))
	before := []byte("- version: \"1\"\n- version: \"1\"\n")
	wantDiag := ".github/workflows/ci.yml: custom manager \"quoted\": possible match loss\n"
	const wantPrefix = "Comparison incomplete\n\n.github/workflows/ci.yml\n" +
		"  custom manager \"quoted\" (regex)\n" +
		"    before: \"1\" × 2\n"
	cases := []struct {
		name    string
		after   []byte
		wantOut string
	}{
		{
			name:    "version-changed",
			after:   []byte("- version: 1\n- version: \"2\"\n"),
			wantOut: wantPrefix + "    after: \"2\" × 1\n    warning: possible match loss\n",
		},
		{
			name:    "count-only",
			after:   []byte("- version: 1\n- version: \"1\"\n"),
			wantOut: wantPrefix + "    after: \"1\" × 1\n    warning: possible match loss\n",
		},
	}
	for _, mode := range []string{"staged", "revision"} {
		t.Run(mode, func(t *testing.T) {
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					args := prepareCustomManagerSnapshots(t, mode, settings, before, tc.after)
					code, out, diag := runCustomManagerDiff(t, args...)
					if code != 1 || out != tc.wantOut || diag != wantDiag {
						t.Fatalf("exit %d, stdout matched expected: %t, diagnostics matched expected: %t", code, out == tc.wantOut, diag == wantDiag)
					}
				})
			}
		})
	}
}

func TestCustomManagerPartialOverlap(t *testing.T) {
	const (
		matchingPattern = `version: (?P<version>[0-9]+)`
		failingPattern  = `version: (?P<version>[0-9]*)`
	)
	before := []byte("version: 1\n")
	after := []byte("version: 2\nversion: 2\nversion: PRIVATE\n")
	matching := customManagerEntry(false, "numeric", matchingPattern)
	failing := customManagerEntry(false, "partial", failingPattern)
	wantOut := "Comparison incomplete\n\n.github/workflows/ci.yml\n  custom manager \"numeric\" (regex)\n    before: \"1\" × 1\n    after: \"2\" × 2\n"
	wantDiag := ".github/workflows/ci.yml: custom manager \"partial\": empty or unmatched version capture\n"
	for _, mode := range []string{"staged", "revision"} {
		t.Run(mode, func(t *testing.T) {
			for _, tc := range []struct {
				name    string
				entries []string
			}{
				{name: "matching-first", entries: []string{matching, failing}},
				{name: "failing-first", entries: []string{failing, matching}},
			} {
				t.Run(tc.name, func(t *testing.T) {
					args := prepareCustomManagerSnapshots(t, mode, customManagerSettings(tc.entries...), before, after)
					code, out, diag := runCustomManagerDiff(t, args...)
					if code != 1 || out != wantOut || diag != wantDiag {
						t.Fatalf("exit %d, stdout matched expected: %t, diagnostics matched expected: %t", code, out == wantOut, diag == wantDiag)
					}
				})
			}
		})
	}
}

func TestCustomManagerLegacyJSONRejectedWithoutMatches(t *testing.T) {
	for _, mode := range []string{"staged", "revision"} {
		t.Run(mode, func(t *testing.T) {
			args := prepareCustomManagerSnapshots(t, mode, customManagerSettings(customManagerEntry(false, "mise-cli", customManagerPattern)), []byte("version: 1.0.0\n"), nil)
			code, out, diag := runCustomManagerDiff(t, append(args, "--json")...)
			if code != 1 || out != "" || !strings.Contains(strings.ToLower(diag), "custom managers") {
				t.Fatalf("exit %d stdout %q stderr %q", code, out, diag)
			}
		})
	}
}

func TestCustomManagerLegacyJSONRejectedWithMatches(t *testing.T) {
	for _, mode := range []string{"staged", "revision"} {
		t.Run(mode, func(t *testing.T) {
			args := prepareCustomManagerSnapshots(t, mode, customManagerSettings(customManagerEntry(false, "mise-cli", customManagerPattern)), customManagerWorkflow("v8.0.0", "2026.12.6"), customManagerWorkflow("v8.0.0", "2026.12.7"))

			code, out, diag := runCustomManagerDiff(t, args...)
			if code != 0 || diag != "" {
				t.Fatalf("text output: exit %d stdout %q stderr %q", code, out, diag)
			}
			for _, want := range []string{`custom manager "mise-cli" (regex)`, `before: "2026.12.6" × 2`, `after: "2026.12.7" × 2`} {
				if !strings.Contains(out, want) {
					t.Errorf("text output missing %q:\n%s", want, out)
				}
			}

			code, out, diag = runCustomManagerDiff(t, append(args, "--json")...)
			if code != 1 || out != "" || !strings.Contains(diag, "custom managers require text output") {
				t.Fatalf("JSON output: exit %d stdout %q stderr %q", code, out, diag)
			}
		})
	}
}

func TestCustomManagerSymlinkCoverage(t *testing.T) {
	for _, mode := range []string{"staged", "revision"} {
		t.Run(mode, func(t *testing.T) {
			if os.PathSeparator == '\\' {
				t.Skip("symlink permissions vary on Windows")
			}
			args := prepareCustomManagerSnapshots(t, mode, customManagerSettings(customManagerEntry(false, "mise-cli", customManagerPattern)), customManagerWorkflow("v8.0.0", "2026.12.6"), nil)
			writeFile(t, "private-target", customManagerWorkflow("v9.0.0", "2026.12.7"))
			if err := os.Remove(".github/workflows/ci.yml"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("../../private-target", ".github/workflows/ci.yml"); err != nil {
				t.Fatal(err)
			}
			testGit(t, "add", "-A")
			if mode == "revision" {
				commitRevision(t, "custom manager symlink")
			}
			code, out, diag := runCustomManagerDiff(t, args...)
			if code != 1 || !strings.Contains(out, "Comparison incomplete") || !strings.Contains(diag, `custom manager "mise-cli": not a regular file`) || strings.Contains(out, "changed requirement") {
				t.Fatalf("exit %d stdout %q stderr %q", code, out, diag)
			}
		})
	}
}

func TestCustomManagerMatchLimits(t *testing.T) {
	pattern := `version: (?P<version>[0-9]+\.[0-9]+\.[0-9]+)`
	for _, mode := range []string{"staged", "revision"} {
		for _, count := range []int{9999, 10000, 10001} {
			t.Run(mode+"/"+strconv.Itoa(count), func(t *testing.T) {
				settings := customManagerSettings(customManagerEntry(false, "mise-cli", pattern))
				before := []byte(strings.Repeat("version: 1.0.0\n", count))
				after := []byte(strings.Repeat("version: 2.0.0\n", count))
				args := prepareCustomManagerSnapshots(t, mode, settings, before, after)
				code, out, diag := runCustomManagerDiff(t, args...)
				if count <= 10000 {
					for _, want := range []string{`before: "1.0.0" × ` + strconv.Itoa(count), `after: "2.0.0" × ` + strconv.Itoa(count)} {
						if code != 0 || !strings.Contains(out, want) || diag != "" {
							t.Fatalf("count %d exit %d missing %q: stdout %q stderr %q", count, code, want, out, diag)
						}
					}
				} else if code != 1 || !strings.Contains(out, "Comparison incomplete") || !strings.Contains(diag, `custom manager "mise-cli": match limit exceeded`) || strings.Contains(out, "changed requirement") {
					t.Fatalf("count %d exit %d stdout %q stderr %q", count, code, out, diag)
				}
			})
		}
	}
}

func TestCustomManagerIndependentMatchLimits(t *testing.T) {
	const pattern = `version: (?P<version>[0-9]+)`
	versions := customManagerEntry(false, "versions", pattern)
	runtime := customManagerEntry(false, "runtime", `runtime: (?P<version>[0-9]+)`)
	versionsFirst := customManagerSettings(versions, runtime)
	runtimeFirst := customManagerSettings(runtime, versions)
	// Managers run in name order. Use a name before runtime to exercise recovery after overflow.
	packagesFirst := customManagerSettings(customManagerEntry(false, "packages", pattern), runtime)

	const runtimeResult = "\n.github/workflows/ci.yml\n" +
		"  custom manager \"runtime\" (regex)\n" +
		"    before: \"20\" × 1\n    after: \"22\" × 1\n"
	const completeOut = runtimeResult + "\n.github/workflows/ci.yml\n" +
		"  custom manager \"versions\" (regex)\n" +
		"    before: \"1\" × 10000\n    after: \"2\" × 10000\n\n2 custom manager results\n"
	const incompleteOut = "Comparison incomplete\n" + runtimeResult
	const limitDiag = ".github/workflows/ci.yml: custom manager \"versions\": match limit exceeded\n"
	const packagesDiag = ".github/workflows/ci.yml: custom manager \"packages\": match limit exceeded\n"

	before := []byte(strings.Repeat("version: 1\n", 10000) + "runtime: 20\n")
	after := []byte(strings.Repeat("version: 2\n", 10000) + "runtime: 22\n")
	cases := []struct {
		name              string
		before, after     []byte
		exit              int
		wantOut, wantDiag string
	}{
		{
			name: "both-at-limit", before: before, after: after,
			exit: 0, wantOut: completeOut,
		},
		{
			name: "baseline-overflow", before: append([]byte("version: 1\n"), before...), after: after,
			exit: 1, wantOut: incompleteOut, wantDiag: limitDiag,
		},
		{
			name: "target-overflow", before: before, after: append([]byte("version: 2\n"), after...),
			exit: 1, wantOut: incompleteOut, wantDiag: limitDiag,
		},
	}
	for _, mode := range []string{"staged", "revision"} {
		for _, tc := range cases {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				check := func(name, settings, wantDiag string) {
					t.Run(name, func(t *testing.T) {
						args := prepareCustomManagerSnapshots(t, mode, settings, tc.before, tc.after)
						code, out, diag := runCustomManagerDiff(t, args...)
						if code != tc.exit || out != tc.wantOut || diag != wantDiag {
							t.Fatalf("exit %d, want %d, stdout matched expected: %t, diagnostics matched expected: %t", code, tc.exit, out == tc.wantOut, diag == wantDiag)
						}
					})
				}
				check("versions-first", versionsFirst, tc.wantDiag)
				check("runtime-first", runtimeFirst, tc.wantDiag)
				if tc.exit == 1 {
					check("packages-first", packagesFirst, packagesDiag)
				}
			})
		}
	}
}

func TestCustomManagerInputLimitPreservesOtherChanges(t *testing.T) {
	for _, mode := range []string{"staged", "revision"} {
		t.Run(mode, func(t *testing.T) {
			initTestRepository(t)
			settings := customManagerSettings(customManagerEntryForFile(false, "large-tools", `^tools\.txt$`, `version: (?P<version>[0-9]+\.[0-9]+\.[0-9]+)`))
			writeFile(t, ".veerc.json", []byte(settings))
			writeFile(t, "tools.txt", []byte("version: 1.0.0\n"))
			writeFile(t, "go.mod", []byte("module example.org/app\n\ngo 1.24\n\nrequire example.org/lib v1.0.0\n"))
			testGit(t, "add", ".")
			commitRevision(t, "custom manager input limit baseline")
			base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))

			oversized := "version: 2.0.0\n"
			oversized += strings.Repeat("x", (1<<20)+1-len(oversized))
			writeFile(t, "tools.txt", []byte(oversized))
			writeFile(t, "go.mod", []byte("module example.org/app\n\ngo 1.24\n\nrequire example.org/lib v1.1.0\n"))
			testGit(t, "add", ".")
			args := []string{"diff", "--staged", "--config"}
			if mode == "revision" {
				commitRevision(t, "custom manager input limit update")
				args = []string{"diff", base + "...HEAD", "--config"}
			}

			code, out, diag := runCustomManagerDiff(t, args...)
			if code != 1 || !strings.Contains(out, "Comparison incomplete") || !strings.Contains(diag, `custom manager "large-tools": input limit exceeded`) {
				t.Fatalf("exit %d stdout %q stderr %q", code, out, diag)
			}
			if !strings.Contains(out, "example.org/lib") || !strings.Contains(out, "v1.0.0") || !strings.Contains(out, "v1.1.0") {
				t.Fatalf("independent go.mod change missing from output: %s", out)
			}
			if strings.Contains(out, "changed requirement") {
				t.Fatalf("incomplete comparison must not print a total: %s", out)
			}
		})
	}
}

func TestCustomManagerDeletionAndTotalMatchLoss(t *testing.T) {
	settings := customManagerSettings(customManagerEntry(false, "quoted", `version: "(?P<version>[0-9]+)"`))
	before := []byte("- version: \"1\"\n")
	const result = "\n.github/workflows/ci.yml\n  custom manager \"quoted\" (regex)\n" +
		"    before: \"1\" × 1\n    after: none\n"
	for _, mode := range []string{"staged", "revision"} {
		t.Run(mode, func(t *testing.T) {
			for _, tc := range []struct {
				name              string
				deleteFile        bool
				exit              int
				wantOut, wantDiag string
			}{
				{
					name:       "deleted",
					deleteFile: true,
					wantOut:    result + "\n1 custom manager result\n",
				},
				{
					name:     "unquoted",
					exit:     1,
					wantOut:  "Comparison incomplete\n" + result + "    warning: possible match loss\n",
					wantDiag: ".github/workflows/ci.yml: custom manager \"quoted\": possible match loss\n",
				},
			} {
				t.Run(tc.name, func(t *testing.T) {
					args := prepareCustomManagerSnapshots(t, mode, settings, before, nil)
					const path = ".github/workflows/ci.yml"
					if tc.deleteFile {
						testGit(t, "rm", path)
					} else {
						writeFile(t, path, []byte("- version: 1\n"))
						testGit(t, "add", path)
					}
					if mode == "revision" {
						commitRevision(t, "remove quoted version")
					}
					code, out, diag := runCustomManagerDiff(t, args...)
					if code != tc.exit || out != tc.wantOut || diag != tc.wantDiag {
						t.Fatalf("exit %d, want %d, stdout matched expected: %t, diagnostics matched expected: %t", code, tc.exit, out == tc.wantOut, diag == tc.wantDiag)
					}
				})
			}
		})
	}
}

func TestCustomManagerPerFileMatchLimit(t *testing.T) {
	settings := customManagerSettings(customManagerEntryForFile(false, "versions", `^[abc]\.txt$`, `v(?P<version>[0-9]+)`))
	const single = "  custom manager \"versions\" (regex)\n    before: \"1\" × 1\n    after: \"2\" × 1\n"
	const first = "\na.txt\n" + single
	const last = "\nc.txt\n" + single
	const middle = "\nb.txt\n  custom manager \"versions\" (regex)\n    before: \"1\" × 10000\n    after: \"2\" × 10000\n"
	before := []byte(strings.Repeat("v1\n", 10000))
	after := []byte(strings.Repeat("v2\n", 10000))
	cases := []struct {
		name              string
		before, after     []byte
		exit              int
		wantOut, wantDiag string
	}{
		{
			name: "at-limit", before: before, after: after,
			wantOut: first + middle + last + "\n3 custom manager results\n",
		},
		{
			name: "baseline-overflow", before: append([]byte("v1\n"), before...), after: after,
			exit: 1, wantOut: "Comparison incomplete\n" + first + last,
			wantDiag: "b.txt: custom manager \"versions\": match limit exceeded\n",
		},
		{
			name: "target-overflow", before: before, after: append([]byte("v2\n"), after...),
			exit: 1, wantOut: "Comparison incomplete\n" + first + last,
			wantDiag: "b.txt: custom manager \"versions\": match limit exceeded\n",
		},
	}
	for _, mode := range []string{"staged", "revision"} {
		for _, tc := range cases {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				initTestRepository(t)
				writeFile(t, ".veerc.json", []byte(settings))
				// Identical blobs at distinct paths must retain separate results.
				writeFile(t, "a.txt", []byte("v1\n"))
				writeFile(t, "b.txt", tc.before)
				writeFile(t, "c.txt", []byte("v1\n"))
				testGit(t, "add", ".")
				commitRevision(t, "per-file limit baseline")
				base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
				writeFile(t, "a.txt", []byte("v2\n"))
				writeFile(t, "b.txt", tc.after)
				writeFile(t, "c.txt", []byte("v2\n"))
				testGit(t, "add", ".")
				comparison := "--staged"
				if mode == "revision" {
					commitRevision(t, "per-file limit update")
					comparison = base + "...HEAD"
				}
				code, out, diag := runCustomManagerDiff(t, "diff", comparison, "--config")
				if code != tc.exit || out != tc.wantOut || diag != tc.wantDiag {
					t.Fatalf("exit %d, want %d, stdout matched expected: %t, diagnostics matched expected: %t", code, tc.exit, out == tc.wantOut, diag == tc.wantDiag)
				}
			})
		}
	}
}
