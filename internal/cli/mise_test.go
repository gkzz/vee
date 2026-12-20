package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	reports "github.com/gkzz/vee/internal/report"
)

// These integration cases exercise the approved mise contract through Git
// snapshots, both CLI modes, and both renderers.
func TestMiseStagedAndRevision(t *testing.T) {
	for _, mode := range []string{"staged", "revision"} {
		for _, format := range []string{"text", "json"} {
			t.Run(mode+"/"+format, func(t *testing.T) {
				initTestRepository(t)
				if err := os.MkdirAll(".config/mise", 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll("apps/api/.config/mise", 0700); err != nil {
					t.Fatal(err)
				}
				writeFile(t, "mise.toml", []byte("[tools]\ngo = \"1.27.3\"\npnpm = \"12.23.0\"\n"))
				writeFile(t, ".config/mise/config.toml", []byte("[tools]\ngo = \"1.26.0\"\n"))
				writeFile(t, "apps/api/mise.toml", []byte("[tools]\nnode = \"22.0.0\"\n"))
				writeFile(t, "apps/api/.mise.toml", []byte("[tools]\npython = \"3.12.0\"\n"))
				writeFile(t, "apps/api/.config/mise/config.toml", []byte("[tools]\nignored = \"1.0.0\"\n"))
				writeFile(t, "mise.local.toml", []byte("[tools]\nignored = \"1.0.0\"\n"))
				writeFile(t, "mise.lock", []byte("ignored = true\n"))
				testGit(t, "add", ".")
				commitRevision(t, "before")
				base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))

				for _, excluded := range []string{"apps/api/.config/mise/config.toml", "mise.local.toml", "mise.lock", "apps/MISE.TOML", "mise.production.toml"} {
					writeFile(t, excluded, []byte("[invalid"))
				}
				writeFile(t, "mise.toml", []byte("[tools]\ngo = \"1.27.4\"\npnpm = \"12.24.0\"\n"))
				writeFile(t, ".config/mise/config.toml", []byte("[tools]\ngo = \"1.26.1\"\n"))
				writeFile(t, "apps/api/mise.toml", []byte("[tools]\nnode = \"22.1.0\"\n"))
				writeFile(t, "apps/api/.mise.toml", []byte("[tools]\npython = \"3.13.0\"\n"))
				testGit(t, "add", ".")
				writeFile(t, "mise.toml", []byte("[unstaged"))
				if mode == "revision" {
					commitRevision(t, "after")
				}
				args := []string{"diff", "--staged"}
				if mode == "revision" {
					args = []string{"diff", base + "...HEAD"}
				}
				if format == "json" {
					args = append(args, "--json")
				}
				var out, diag bytes.Buffer
				code := Run(t.Context(), args, &out, &diag)
				if code != 0 || diag.Len() != 0 {
					t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), diag.String())
				}
				if format == "text" {
					for _, want := range []string{"tools:go", "1.27.3", "1.27.4", "tools:pnpm", "apps/api/.mise.toml", "apps/api/mise.toml", ".config/mise/config.toml"} {
						if !strings.Contains(out.String(), want) {
							t.Errorf("text output missing %q: %s", want, out.String())
						}
					}
					for _, excluded := range []string{"ignored", "mise.local.toml", "mise.lock", "apps/api/.config"} {
						if strings.Contains(out.String(), excluded) {
							t.Errorf("text output contains excluded %q: %s", excluded, out.String())
						}
					}
					return
				}
				var report reports.Report
				if err := json.Unmarshal(out.Bytes(), &report); err != nil {
					t.Fatal(err)
				}
				want := []struct{ file, tool, before, after string }{
					{".config/mise/config.toml", "go", "1.26.0", "1.26.1"},
					{"apps/api/.mise.toml", "python", "3.12.0", "3.13.0"},
					{"apps/api/mise.toml", "node", "22.0.0", "22.1.0"},
					{"mise.toml", "go", "1.27.3", "1.27.4"},
					{"mise.toml", "pnpm", "12.23.0", "12.24.0"},
				}
				if !report.Complete || len(report.Changes) != len(want) || len(report.Diagnostics) != 0 {
					t.Fatalf("unexpected report: %s", out.String())
				}
				for i, expected := range want {
					row := report.Changes[i]
					if row.Manager != "mise" || row.PackageFile != expected.file || row.DepName != expected.tool ||
						row.Before == nil || *row.Before != (reports.Declaration{DepType: "tools", Value: expected.before}) ||
						row.After == nil || *row.After != (reports.Declaration{DepType: "tools", Value: expected.after}) ||
						row.ChangeType != "modified" || row.VersionChange == nil || *row.VersionChange != "upgrade" {
						got, _ := json.Marshal(row)
						t.Errorf("changes[%d]: got %s, want mise tools upgrade %+v", i, got, expected)
					}
				}
			})
		}
	}
}

func TestMiseMinVersionRemainsExcluded(t *testing.T) {
	const lower = "min_version = '2026.1.0'\n"
	const higher = "min_version = '2026.2.0'\n"
	const noChanges = "No dependency changes.\n"
	const goText = "mise.toml\n  ↑ tools:go  1.27.3 → 1.27.4\n\n1 changed requirement\n"
	const goReport = `{"schemaVersion":1,"complete":true,"changes":[` +
		`{"manager":"mise","packageFile":"mise.toml","depName":"go",` +
		`"before":{"depType":"tools","value":"1.27.3"},"after":{"depType":"tools","value":"1.27.4"},` +
		`"changeType":"modified","versionChange":"upgrade"}],"diagnostics":[]}`
	for _, tc := range []struct{ name, before, after, text, report string }{
		{"added", "", lower, noChanges, emptyReport},
		{"raised", lower, higher, noChanges, emptyReport},
		{"lowered", higher, lower, noChanges, emptyReport},
		{"removed", lower, "", noChanges, emptyReport},
		{"with tool upgrade", lower + "[tools]\ngo = '1.27.3'\n", higher + "[tools]\ngo = '1.27.4'\n", goText, goReport},
	} {
		t.Run(tc.name, func(t *testing.T) {
			initTestRepository(t)
			writeFile(t, "mise.toml", []byte(tc.before))
			testGit(t, "add", "mise.toml")
			commitRevision(t, "before")
			writeFile(t, "mise.toml", []byte(tc.after))
			testGit(t, "add", "mise.toml")

			check := func(target string) {
				t.Helper()
				for _, format := range []string{"text", "json"} {
					args := []string{"diff", target}
					want := tc.text
					if format == "json" {
						args = append(args, "--json")
						want = tc.report + "\n"
					}
					var out, diag bytes.Buffer
					if code := Run(t.Context(), args, &out, &diag); code != 0 || out.String() != want || diag.Len() != 0 {
						t.Errorf("%v: exit %d stdout %q stderr %q, want stdout %q and no stderr", args, code, out.String(), diag.String(), want)
					}
				}
			}
			check("--staged")
			commitRevision(t, "after")
			base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD^")))
			check(base + "...HEAD")
		})
	}
}

func TestMiseInlineVersionUpdate(t *testing.T) {
	const path = ".config/mise/config.toml"
	const text = path + "\n  ↑ tools:go  1.26.0 → 1.27.0\n" +
		"  ? tools:maestro  cli-2.8.0 → cli-2.11.0 (version ordering unknown)\n\n2 changed requirements\n"
	for _, tc := range []struct{ name, extra string }{
		{"version only", ""},
		{"with minimum release age", `, minimum_release_age = "14d"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			initTestRepository(t)
			if err := os.MkdirAll(".config/mise", 0700); err != nil {
				t.Fatal(err)
			}
			stage := func(maestro, goVersion string) {
				t.Helper()
				config := fmt.Sprintf("[tools]\nmaestro = { version = %q%s }\ngo = %q\n", maestro, tc.extra, goVersion)
				writeFile(t, path, []byte(config))
				testGit(t, "add", path)
			}
			stage("cli-2.8.0", "1.26.0")
			commitRevision(t, "before")
			stage("cli-2.11.0", "1.27.0")

			check := func(target string) {
				t.Helper()
				checkRevisionDiff(t, []string{"diff", target}, 0, text, "")
				var out, diag bytes.Buffer
				args := []string{"diff", target, "--json"}
				if code := Run(t.Context(), args, &out, &diag); code != 0 || diag.Len() != 0 {
					t.Fatalf("%v: exit %d stdout %q stderr %q", args, code, out.String(), diag.String())
				}
				var got reports.Report
				if err := json.Unmarshal(out.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
				if got.SchemaVersion != 1 || !got.Complete || len(got.Diagnostics) != 0 || len(got.Changes) != 2 {
					t.Fatalf("unexpected report: %s", out.String())
				}
				row := got.Changes[1]
				if row.Manager != "mise" || row.PackageFile != path || row.DepName != "maestro" ||
					row.ChangeType != "modified" || row.VersionChange == nil || *row.VersionChange != "unknown" {
					t.Fatalf("unexpected Maestro change: %s", out.String())
				}
				writeFile(t, "report.json", out.Bytes())
				for _, source := range []string{"report.json", "-"} {
					var stdin bytes.Reader
					if source == "-" {
						stdin.Reset(out.Bytes())
					}
					var shown, showDiag bytes.Buffer
					if code := runShow([]string{source}, &stdin, &shown, &showDiag); code != 0 || shown.String() != text || showDiag.Len() != 0 {
						t.Errorf("show %s: exit %d stdout %q stderr %q", source, code, shown.String(), showDiag.String())
					}
				}
			}
			check("--staged")
			commitRevision(t, "after")
			base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD^")))
			check(base + "...HEAD")
		})
	}
}

func TestMiseUnsupportedFileKeepsOtherManagerRows(t *testing.T) {
	initTestRepository(t)
	writeFile(t, "go.mod", []byte("module example.org/project\n\nrequire example.org/lib v1.0.0\n"))
	writeFile(t, "package.json", []byte(`{"dependencies":{"pkg":"1.0.0"}}`))
	if err := os.Mkdir("other", 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, "other/mise.toml", []byte("[tools]\nnode = \"20.0.0\"\n"))
	writeFile(t, "mise.toml", []byte("[tools]\ngo = [\"1.26.0\", \"1.27.0\"]\npnpm = \"12.23.0\"\n"))
	testGit(t, "add", ".")
	commitRevision(t, "before")
	writeFile(t, "go.mod", []byte("module example.org/project\n\nrequire example.org/lib v1.1.0\n"))
	writeFile(t, "package.json", []byte(`{"dependencies":{"pkg":"1.1.0"}}`))
	writeFile(t, "other/mise.toml", []byte("[tools]\nnode = \"20.1.0\"\n"))
	writeFile(t, "mise.toml", []byte("[tools]\ngo = [\"1.26.0\", \"1.27.0\"]\npnpm = \"12.24.0\"\n"))
	testGit(t, "add", ".")
	for _, jsonFormat := range []bool{false, true} {
		args := []string{"diff", "--staged"}
		if jsonFormat {
			args = append(args, "--json")
		}
		var out, diag bytes.Buffer
		code := Run(t.Context(), args, &out, &diag)
		if jsonFormat {
			var report reports.Report
			if err := json.Unmarshal(out.Bytes(), &report); err != nil || report.Complete || len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != "unsupportedMiseDeclaration" || diag.Len() != 0 {
				t.Fatalf("unexpected JSON %s stderr %s", out.String(), diag.String())
			}
		}
		if code != 1 || !strings.Contains(out.String(), "example.org/lib") || !strings.Contains(out.String(), "pkg") || !strings.Contains(out.String(), "other/mise.toml") || strings.Contains(out.String(), "pnpm") || (!jsonFormat && !strings.Contains(diag.String(), "mise.toml")) {
			t.Fatalf("json=%v exit %d stdout %q stderr %q", jsonFormat, code, out.String(), diag.String())
		}
	}
}

func TestMiseMalformedTOMLFailsWithoutOutput(t *testing.T) {
	initTestRepository(t)
	writeFile(t, "mise.toml", []byte("[tools]\ngo = \"1.27.3\"\n"))
	testGit(t, "add", "mise.toml")
	commitRevision(t, "before")
	writeFile(t, ".mise.toml", []byte("tools.node=[]"))
	testGit(t, "add", ".mise.toml")
	writeFile(t, "mise.toml", []byte("[env]\nTOKEN = privateExampleValue\n"))
	testGit(t, "add", "mise.toml")
	for _, jsonFormat := range []bool{false, true} {
		args := []string{"diff", "--staged"}
		if jsonFormat {
			args = append(args, "--json")
		}
		var out, diag bytes.Buffer
		if code := Run(t.Context(), args, &out, &diag); code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), "mise.toml") || !strings.Contains(diag.String(), "line 2") || strings.Contains(diag.String(), "privateExampleValue") {
			t.Errorf("json=%v exit %d stdout %q stderr %q", jsonFormat, code, out.String(), diag.String())
		}
	}
}
