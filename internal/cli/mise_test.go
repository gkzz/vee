package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/diff"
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
				var report diffReport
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
						row.Before == nil || *row.Before != (declaration{"tools", expected.before}) ||
						row.After == nil || *row.After != (declaration{"tools", expected.after}) ||
						row.ChangeType != "modified" || row.VersionChange == nil || *row.VersionChange != "upgrade" {
						got, _ := json.Marshal(row)
						t.Errorf("changes[%d]: got %s, want mise tools upgrade %+v", i, got, expected)
					}
				}
			})
		}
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
			var report diffReport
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

func TestMiseOrdering(t *testing.T) {
	long := strings.Repeat("9", 80)
	for _, tt := range []struct {
		old, next string
		want      versionChange
	}{
		{"2.10.0", "2.9.0", versionDowngrade},
		{long + ".0.0", "1" + long + ".0.0", versionUpgrade},
		{"01.2.3", "1.2.4", versionUnknown},
		{"1.2.3 ", "1.2.3", versionUnknown},
		{"lts", "latest", versionUnknown},
		{"temurin-21", "temurin-25", versionUnknown},
		{"v1.0.0", "v2.0.0", versionUnknown},
	} {
		got := classifyVersionChange(diff.RequirementChange{Path: "mise.toml", Before: tt.old, After: tt.next})
		if got != tt.want {
			t.Errorf("%q to %q: %s", tt.old, tt.next, got)
		}
	}
}
