package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/report"
)

func TestMiseMinimumPlayback(t *testing.T) {
	const tools = "tools.mise='1.0.0'\n"
	const updated = "tools.mise='2.0.0'\n"
	const bad = "min_version=['secret']\n"
	const minimum = "min_version='1.0.0'\n"
	for _, tc := range []struct {
		name, before, after string
		exit                int
		types               string
	}{
		{"both", minimum + tools, "min_version='2.0.0'\n" + updated, 0, "minimum,tools"},
		{"replace", minimum, tools, 0, "minimum,tools"},
		{"invalid before", bad + tools, minimum + updated, 1, "tools"},
		{"invalid after", minimum + tools, bad + updated, 1, "tools"},
		{"both invalid", bad + tools, bad + updated, 1, "tools"},
		{"empty to alias", "min_version=''", "min_version=\"edge\\npreview\"", 0, "minimum"},
		{"decoded equal", "min_version='a'", "min_version=\"\\u0061\"", 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			initTestRepository(t)
			writeFile(t, "mise.toml", []byte(tc.before))
			testGit(t, "add", "mise.toml")
			commitRevision(t, "before")
			writeFile(t, "mise.toml", []byte(tc.after))
			testGit(t, "add", "mise.toml")
			var text, diag, data, errOut bytes.Buffer
			args := []string{"diff", "--mise-min-version", "--staged"}
			if code := Run(t.Context(), args, &text, &diag); code != tc.exit {
				t.Fatalf("text exit %d: %s", code, &diag)
			}
			if code := Run(t.Context(), append(args, "--json"), &data, &errOut); code != tc.exit || errOut.Len() != 0 {
				t.Fatalf("JSON exit %d: %s", code, &errOut)
			}
			r, err := report.ReadJSON(data.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			var types []string
			for _, c := range r.Changes {
				if c.DepName != "mise" || c.Manager != "mise" {
					t.Fatal(data.String())
				}
				types = append(types, c.DisplayType())
			}
			if strings.Join(types, ",") != tc.types || r.Complete != (tc.exit == 0) {
				t.Fatal(data.String())
			}
			if tc.exit == 1 && (len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != "unsupportedMiseMinVersion" || !strings.Contains(diag.String(), "mise.toml: ") || !strings.Contains(diag.String(), "min_version") || strings.Contains(data.String(), "secret") || !strings.HasPrefix(text.String(), "Comparison incomplete\n")) {
				t.Fatal(data.String(), diag.String())
			}
			if tc.name == "replace" && (r.Changes[0].ChangeType != "removed" || r.Changes[1].ChangeType != "added") {
				t.Fatal(data.String())
			}
			if tc.name == "empty to alias" && (!strings.Contains(text.String(), `"" → "edge\npreview"`) || !strings.Contains(data.String(), `"versionChange":"unknown"`)) {
				t.Fatal(text.String(), data.String())
			}
			writeFile(t, "report.json", data.Bytes())
			for _, src := range []string{"-", "report.json"} {
				var out, stderr bytes.Buffer
				if code := runShow([]string{src}, bytes.NewReader(data.Bytes()), &out, &stderr); code != tc.exit || out.String() != text.String() || stderr.String() != diag.String() {
					t.Errorf("show %s: exit %d %q %q", src, code, out.String(), stderr.String())
				}
			}
		})
	}
}

func TestMiseMinVersionOptIn(t *testing.T) {
	const lower = "min_version = '2026.1.0'\n"
	const higher = "min_version = '2026.2.0'\n"
	const prefix = `{"manager":"mise","packageFile":"mise.toml","depName":"mise",`
	const low = `{"depType":"minimum","value":"2026.1.0"}`
	const high = `{"depType":"minimum","value":"2026.2.0"}`
	const raised = prefix + `"before":` + low + `,"after":` + high + `,"changeType":"modified","versionChange":"upgrade"}`
	const goUpgrade = `{"manager":"mise","packageFile":"mise.toml","depName":"go","before":{"depType":"tools","value":"1.27.3"},"after":{"depType":"tools","value":"1.27.4"},"changeType":"modified","versionChange":"upgrade"}`
	for _, tc := range []struct{ name, before, after, text, rows string }{
		{"added", "", lower, "  + minimum:mise  2026.1.0\n\n1 changed requirement", prefix + `"before":null,"after":` + low + `,"changeType":"added","versionChange":null}`},
		{"raised", lower, higher, "  ↑ minimum:mise  2026.1.0 → 2026.2.0\n\n1 changed requirement", raised},
		{"lowered", higher, lower, "  ↓ minimum:mise  2026.2.0 → 2026.1.0\n\n1 changed requirement", prefix + `"before":` + high + `,"after":` + low + `,"changeType":"modified","versionChange":"downgrade"}`},
		{"removed", lower, "", "  - minimum:mise  2026.1.0\n\n1 changed requirement", prefix + `"before":` + low + `,"after":null,"changeType":"removed","versionChange":null}`},
		{"with tool upgrade", lower + "tools.go='1.27.3'", higher + "tools.go='1.27.4'", "  ↑ tools:go  1.27.3 → 1.27.4\n  ↑ minimum:mise  2026.1.0 → 2026.2.0\n\n2 changed requirements", goUpgrade + "," + raised},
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
				const opt = "--mise-min-version"
				text := "mise.toml\n" + tc.text + "\n"
				data := `{"schemaVersion":1,"complete":true,"changes":[` + tc.rows + `],"diagnostics":[]}` + "\n"
				for _, test := range []struct {
					args []string
					want string
				}{
					{[]string{"diff", opt, target}, text},
					{[]string{"diff", target, opt}, text},
					{[]string{"diff", opt, "--json", target}, data},
					{[]string{"diff", "--json", opt, target}, data},
					{[]string{"diff", opt, target, "--json"}, data},
					{[]string{"diff", "--json", target, opt}, data},
					{[]string{"diff", target, opt, "--json"}, data},
					{[]string{"diff", target, "--json", opt}, data},
				} {
					var out, diag bytes.Buffer
					if code := Run(t.Context(), test.args, &out, &diag); code != 0 || out.String() != test.want || diag.Len() != 0 {
						t.Errorf("%v: exit %d stdout %q stderr %q, want stdout %q", test.args, code, out.String(), diag.String(), test.want)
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
