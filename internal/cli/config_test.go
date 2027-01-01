package cli

import (
	"bytes"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/diff"
)

const validRule = `{"name":"node","filePattern":"^private$","matchPattern":"(?P<version>[0-9]+)"}`
const explicitRegex = `{"name":"node","customType":"regex","filePattern":"^private$","matchPattern":"(?P<version>[0-9]+)"}`

func TestCustomManagerType(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	var configurations []projectSettings
	for _, manager := range []string{validRule, explicitRegex} {
		raw := `{"customManagers":[` + manager + `]}`
		writeFile(t, ".veerc.json", []byte(raw))
		var out, diag bytes.Buffer
		if code := Run(t.Context(), []string{"config", "validate"}, &out, &diag); code != 0 || out.String() != "Valid .veerc.json\n" || diag.Len() != 0 {
			t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), diag.String())
		}
		got, err := parseSettings(raw)
		if err != nil || len(got.customManagers) != 1 {
			t.Fatalf("expected one manager: %v", err)
		}
		if got.customManagers[0].CustomType != "regex" {
			t.Fatal("expected regex manager")
		}
		configurations = append(configurations, got)
		if opts, err := resolveSettings(diff.Options{}, raw); err != nil || len(opts.CustomManagers) != 1 || !opts.CustomManagers[0].Matches("private") {
			t.Fatalf("unexpected baseline result: %v", err)
		}
	}
	if !slices.Equal(configurations[0].customManagers, configurations[1].customManagers) {
		t.Fatal("implicit and explicit regex managers must be equivalent")
	}
}

func TestInvalidCustomManagerType(t *testing.T) {
	for _, tc := range []struct{ managers, reason, private string }{
		{strings.Replace(explicitRegex, `"regex"`, `"private"`, 1), ".customType must be", "private"},
		{strings.Replace(explicitRegex, `"regex"`, `"Regex"`, 1), ".customType must be", "Regex"},
		{strings.Replace(explicitRegex, `"regex"`, `"REGEX"`, 1), ".customType must be", "REGEX"},
		{strings.Replace(explicitRegex, `"regex"`, `" regex"`, 1), ".customType must be", " regex"},
		{strings.Replace(explicitRegex, `"regex"`, `"regex "`, 1), ".customType must be", "regex "},
		{strings.Replace(explicitRegex, `"regex"`, `"jsonata"`, 1), ".customType must be", "jsonata"},
		{strings.Replace(explicitRegex, `"regex"`, `""`, 1), ".customType must be", `""`},
		{strings.Replace(explicitRegex, `"regex"`, "null", 1), ".customType must be a string", "null"},
		{strings.Replace(explicitRegex, `"regex"`, "1", 1), ".customType must be a string", `"customType":1`},
		{strings.Replace(explicitRegex, `"regex"`, "true", 1), ".customType must be a string", "true"},
		{strings.Replace(explicitRegex, `"regex"`, "[]", 1), ".customType must be a string", "[]"},
		{strings.Replace(explicitRegex, `"regex"`, "{}", 1), ".customType must be a string", "{}"},
		{strings.Replace(explicitRegex, `"regex"`, `"regex","customType":"regex"`, 1), "unknown or duplicate field", `"customType":"regex"`},
		{strings.Replace(explicitRegex, `"regex"`, `"regex","custom\u0054ype":"regex"`, 1), "unknown or duplicate field", `"custom\u0054ype"`},
		{strings.Replace(explicitRegex, "customType", "customtype", 1), "unknown or duplicate field", "customtype"},
		{`{"customType":"regex","name":"node","filePattern":"."}`, "requires name, filePattern and matchPattern", "customType"},
		{validRule + "," + explicitRegex, "customManagers[1].name", ""},
		{strings.Replace(explicitRegex, `"regex"`, `"private"`, 1) + ",{}", "customManagers[1] requires", "private"},
		{strings.Replace(explicitRegex, "version", "other", 1), ".matchPattern", ""},
	} {
		raw := `{"customManagers":[` + tc.managers + `]}`
		_, local := parseSettings(raw)
		_, baseline := resolveSettings(diff.Options{}, raw)
		if local == nil || baseline == nil || local.Error() != baseline.Error() || !strings.Contains(local.Error(), tc.reason) || strings.Contains(local.Error(), "private") || tc.private != "" && strings.Contains(local.Error(), tc.private) {
			t.Errorf("want %q without private values, got local %v, baseline %v", tc.reason, local, baseline)
		}
	}
}

func TestConfigValidate(t *testing.T) {
	t.Chdir(t.TempDir())
	installGitWrapper(t, "touch called; exit 99")
	check := func(want int, args ...string) {
		t.Helper()
		var out, diag bytes.Buffer
		code := Run(t.Context(), append([]string{"config"}, args...), &out, &diag)
		if code != want || (want == 0) != (out.Len() > 0) || (want != 0) != (diag.Len() > 0) || strings.Contains(diag.String(), "private") {
			t.Fatalf("%v: exit %d stdout %q stderr %q", args, code, out.String(), diag.String())
		}
	}
	check(0, "--help")
	check(0, "validate", "-h")
	check(0, "preview", "--help")
	check(0, "show", "--help")
	check(2, "show", "extra")
	check(1, "show")
	check(2, "preview", "--config")
	check(2)
	check(2, "validate", "--help", "extra")
	check(2, "validate", "--config")
	check(1, "validate")
	if err := os.Symlink("missing", "private"); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"{}", disabledSettings, `{"customManagers":[]}`, `{"customManagers":[` + validRule + `]}`, "{}" + strings.Repeat(" ", (1<<20)-2)} {
		writeFile(t, ".veerc.json", []byte(raw))
		check(0, "validate")
	}
	for _, raw := range []string{"{}" + strings.Repeat(" ", (1<<20)-1), `{"managers":null}`, `{"customManagers":[` + validRule + "," + validRule + `]}`} {
		writeFile(t, ".veerc.json", []byte(raw))
		check(1, "validate")
		check(1, "show")
	}
	if _, err := os.Stat("called"); !os.IsNotExist(err) {
		t.Fatal("validation invoked Git")
	}
}

func TestCustomRuleSettings(t *testing.T) {
	for _, value := range []string{
		"null", "{}", "[null]", "[{}]", "[" + validRule + "," + validRule + "]",
		`[{"name":"x","matchPattern":"(?P<version>a)"}]`,
		`[{"name":"x","filePattern":null,"matchPattern":"(?P<version>a)"}]`,
		`[{"name":"x","filePattern":"private","matchPattern":"private["}]`,
		`[{"name":"x","Name":"x","filePattern":".","matchPattern":"(?P<version>a)"}]`,
		`[{"name":"x","na\u006de":"x","filePattern":".","matchPattern":"(?P<version>a)"}]`,
	} {
		raw := `{"customManagers":` + value + "}"
		_, err := parseSettings(raw)
		_, comparison := resolveSettings(diff.Options{}, raw)
		if err == nil || comparison == nil || err.Error() != comparison.Error() || strings.Contains(err.Error(), "private") {
			t.Errorf("validation mismatch: %v, %v", err, comparison)
		}
	}
}

func TestConfigRejectsLinkedSettings(t *testing.T) {
	t.Chdir(t.TempDir())
	writeFile(t, "valid.json", []byte("{}"))
	if err := os.Symlink("valid.json", ".veerc.json"); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if code := Run(t.Context(), []string{"config", "validate"}, &out, &diag); code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), "regular file") {
		t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), diag.String())
	}
}

func TestConfigChecksLocalSettingsWithoutChangingDiffBaseline(t *testing.T) {
	initTestRepository(t)
	writeFile(t, ".veerc.json", []byte(`{"customManagers":[`+explicitRegex+`]}`))
	testGit(t, "add", ".")
	commitRevision(t, "custom baseline")
	writeFile(t, ".veerc.json", []byte("{}"))
	var out, diag bytes.Buffer
	args := []string{"config", "validate"}
	if code := Run(t.Context(), args, &out, &diag); code != 0 || out.String() != "Valid .veerc.json\n" || diag.Len() != 0 {
		t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), diag.String())
	}
	if code := Run(t.Context(), args, &shortFailWriter{}, &diag); code != 1 {
		t.Fatalf("write failure returned %d", code)
	}
	for _, mode := range []string{"--staged", "HEAD...HEAD"} {
		out.Reset()
		diag.Reset()
		if code := Run(t.Context(), []string{"diff", mode, "--config", "--json"}, &out, &diag); code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), "custom managers require text output") {
			t.Fatalf("%s: exit %d stdout %q stderr %q", mode, code, out.String(), diag.String())
		}
	}
}

func TestConfigPreviewUsesLocalSettingsAndReportsOverlaps(t *testing.T) {
	initTestRepository(t)
	writeFile(t, ".veerc.json", []byte(`{"customManagers":[]}`))
	writeFile(t, "tools.txt", []byte("version v6\n"))
	testGit(t, "add", ".veerc.json", "tools.txt")
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline without custom managers")
	writeFile(t, "tools.txt", []byte("version v7\n"))
	testGit(t, "add", "tools.txt")
	args := []string{"diff", "--staged", "--config"}
	plan := []string{"diff", "--staged", "--config", "--dry-run"}
	checkRevisionDiff(t, plan, 0, "No checks planned\n", "")
	code, before, stderr := runCustomManagerDiff(t, args...)
	if code != 0 || stderr != "" {
		t.Fatalf("baseline: %d %s", code, stderr)
	}
	writeFile(t, ".veerc.json", []byte(`{"customManagers":[{"name":"first","filePattern":"^tools\\.txt$","matchPattern":"v(?P<version>[0-9]+)"},{"name":"second","customType":"regex","filePattern":"^tools\\.txt$","matchPattern":"v(?P<version>[0-9]+)"},{"name":"missing","filePattern":"^absent$","matchPattern":"v(?P<version>[0-9]+)"}]}`))
	var out, diag bytes.Buffer
	if code := Run(t.Context(), []string{"config", "preview"}, &out, &diag); code != 0 || diag.Len() != 0 {
		t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), diag.String())
	}
	for _, want := range []string{`"first" "tools.txt": "7" × 1`, `"second" "tools.txt": "7" × 1`, `Unmatched rule "missing"`, `Possible overlap in "tools.txt": "first", "second"`} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in %q", want, out.String())
		}
	}
	if strings.Contains(out.String(), "version v7") {
		t.Fatalf("preview exposed source line: %q", out.String())
	}
	out.Reset()
	if code := Run(t.Context(), []string{"config", "show"}, &out, &diag); code != 0 || !strings.Contains(out.String(), `Custom manager: "first" (regex)`) {
		t.Fatalf("local settings: %s %s", out.String(), diag.String())
	}
	checkRevisionDiff(t, plan, 0, "No checks planned\n", "")
	checkRevisionDiff(t, args, 0, before, "")
}

func TestPreviewOverlapsOnlySharedCaptures(t *testing.T) {
	initTestRepository(t)
	writeFile(t, "tools", []byte("node=v7\nnode=v7\ngo=v7\n"))
	testGit(t, "add", "tools")
	node := customManagerEntryForFile(false, "node", "tools", "node=v(?P<version>[0-9]+)")
	goRule := customManagerEntryForFile(true, "go", "tools", "go=v(?P<version>[0-9]+)")
	first := customManagerEntryForFile(true, "first", "tools", "^node=v(?P<version>[0-9]+)\\n")
	for _, tc := range []struct {
		rules []string
		want  string
	}{
		{[]string{node, goRule}, ""},
		{[]string{goRule, node, first}, `Possible overlap in "tools": "first", "node"`},
		{[]string{first, node, goRule}, `Possible overlap in "tools": "first", "node"`},
	} {
		writeFile(t, ".veerc.json", []byte(customManagerSettings(tc.rules...)))
		var out, diag bytes.Buffer
		if code := Run(t.Context(), []string{"config", "preview"}, &out, &diag); code != 0 || diag.Len() != 0 {
			t.Fatalf("exit %d: %s", code, diag.String())
		}
		var warnings []string
		for _, line := range strings.Split(out.String(), "\n") {
			if strings.HasPrefix(line, "Possible overlap") {
				warnings = append(warnings, line)
			}
		}
		if strings.Join(warnings, "\n") != tc.want || !strings.Contains(out.String(), `"node" "tools": "7" × 2`) || !strings.Contains(out.String(), `"go" "tools": "7" × 1`) {
			t.Errorf("want warning %q, got %s", tc.want, out.String())
		}
	}
}

func TestPreviewConflictScansWorktreeOnce(t *testing.T) {
	initTestRepository(t)
	writeFile(t, ".veerc.json", []byte(customManagerSettings(
		customManagerEntryForFile(false, "first", "tools", "v(?P<version>[0-9]+)"),
		customManagerEntryForFile(true, "second", "tools", "v(?P<version>[0-9]+)"),
	)))
	var entries strings.Builder
	for _, stage := range []string{"1", "2", "3"} {
		writeFile(t, "tools", []byte("v"+stage))
		id := strings.TrimSpace(string(revisionGitOutput(t, "hash-object", "-w", "tools")))
		entries.WriteString("100644 " + id + " " + stage + "\ttools\n")
	}
	update := exec.Command("git", "-c", "core.hooksPath=/dev/null", "update-index", "--index-info")
	update.Stdin = strings.NewReader(entries.String())
	if out, err := update.CombinedOutput(); err != nil {
		t.Fatalf("update-index: %v: %s", err, out)
	}
	writeFile(t, "tools", []byte("v7 v7"))
	var out, diag bytes.Buffer
	if code := Run(t.Context(), []string{"config", "preview"}, &out, &diag); code != 0 || diag.Len() != 0 {
		t.Fatalf("exit %d: %s", code, diag.String())
	}
	for _, want := range []string{`"first" "tools": "7" × 2`, `"second" "tools": "7" × 2`, `Possible overlap in "tools": "first", "second"`} {
		if strings.Count(out.String(), want) != 1 {
			t.Fatalf("expected %q once, got %q", want, out.String())
		}
	}
}

func TestPreviewSymlinkReportsIncomplete(t *testing.T) {
	initTestRepository(t)
	writeFile(t, ".veerc.json", []byte(customManagerSettings(customManagerEntryForFile(false, "tool", "tools", "v(?P<version>[0-9]+)"))))
	writeFile(t, "target", []byte("v9876"))
	if err := os.Symlink("target", "tools"); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	testGit(t, "add", "tools")
	var out, diag bytes.Buffer
	code := Run(t.Context(), []string{"config", "preview"}, &out, &diag)
	if code != 0 || diag.Len() != 0 || out.String() != "Built-in checks: gomod.requirements, npm.dependencies, mise.tools\n\"tool\" \"tools\": coverage incomplete (not a regular file)\n" {
		t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), diag.String())
	}
}

func TestPreviewKeepsBaselineFindings(t *testing.T) {
	t.Run("staged", func(t *testing.T) { checkPreviewBaseline(t, "--staged") })
	t.Run("revision", func(t *testing.T) { checkPreviewBaseline(t, "base...HEAD") })
}

func checkPreviewBaseline(t *testing.T, target string) {
	t.Helper()
	initTestRepository(t)
	baseline := customManagerSettings(customManagerEntryForFile(false, "baseline", "tools", "v(?P<version>[0-9]+)"))
	writeFile(t, ".veerc.json", []byte(baseline))
	writeFile(t, "tools", []byte("v1"))
	testGit(t, "add", ".")
	commitRevision(t, "baseline")
	writeFile(t, "tools", []byte("v2"))
	testGit(t, "add", "tools")
	if target != "--staged" {
		testGit(t, "branch", "base")
		writeFile(t, ".veerc.json", []byte("{}"))
		testGit(t, "add", ".veerc.json")
		commitRevision(t, "update tools and remove the baseline manager")
	}
	diffArgs := []string{"diff", target, "--config"}
	planArgs := []string{"diff", target, "--config", "--dry-run"}
	checkRevisionDiff(t, planArgs, 0, `"tools": custom "baseline"`+"\n", "")
	code, before, diag := runCustomManagerDiff(t, diffArgs...)
	if code != 0 || diag != "" || !strings.Contains(before, `custom manager "baseline"`) || !strings.Contains(before, `after: "2" × 1`) {
		t.Fatalf("unexpected comparison for %s: %d %q %q", target, code, before, diag)
	}
	proposed := `{"managers":{"github-actions":{"step":{"enabled":true}}},"customManagers":[` + customManagerEntryForFile(true, "local", "tools", "v(?P<version>[0-9]+)") + `]}`
	writeFile(t, ".veerc.json", []byte(proposed))
	writeFile(t, "tools", []byte("v3"))
	index := string(revisionGitOutput(t, "ls-files", "--stage"))
	var out, stderr bytes.Buffer
	if code := Run(t.Context(), []string{"config", "preview"}, &out, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatalf("preview exit %d: %s", code, stderr.String())
	}
	if !strings.Contains(out.String(), "Built-in checks: gomod.requirements, npm.dependencies, mise.tools, github-actions.step\n") ||
		!strings.Contains(out.String(), `"local" "tools": "3" × 1`) || strings.Contains(out.String(), "baseline") {
		t.Errorf("unexpected local preview: %q", out.String())
	}
	if data, err := os.ReadFile(".veerc.json"); err != nil || string(data) != proposed || string(revisionGitOutput(t, "ls-files", "--stage")) != index {
		t.Fatal("preview changed settings or index entries")
	}
	if data, err := os.ReadFile("tools"); err != nil || string(data) != "v3" {
		t.Fatalf("tools after preview: got %q, want v3 (read error: %v)", data, err)
	}
	checkRevisionDiff(t, planArgs, 0, `"tools": custom "baseline"`+"\n", "")
	if code, after, diag := runCustomManagerDiff(t, diffArgs...); code != 0 || diag != "" || after != before {
		t.Fatalf("comparison changed after preview: %d %q %q", code, after, diag)
	}
}

func TestPreviewRegexDefaultAndOrder(t *testing.T) {
	initTestRepository(t)
	writeFile(t, "tools", []byte("v7 v7"))
	testGit(t, "add", "tools")
	var first string
	for _, explicit := range []bool{false, true} {
		a := customManagerEntryForFile(explicit, "a", "tools", "v(?P<version>[0-9]+)")
		b := customManagerEntryForFile(true, "b", "tools", "v(?P<version>[0-9]+)")
		for _, settings := range []string{customManagerSettings(a, b), customManagerSettings(b, a)} {
			writeFile(t, ".veerc.json", []byte(settings))
			var out, diag bytes.Buffer
			code := Run(t.Context(), []string{"config", "preview"}, &out, &diag)
			if code != 0 || diag.Len() != 0 || !strings.Contains(out.String(), `Possible overlap in "tools": "a", "b"`) {
				t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), diag.String())
			}
			if first == "" {
				first = out.String()
			} else if out.String() != first {
				t.Fatalf("preview changed with type or order: %q vs %q", out.String(), first)
			}
		}
	}
}

func TestPreviewRejectsLinkedAncestors(t *testing.T) {
	initTestRepository(t)
	if err := os.MkdirAll("nested/dir", 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, ".veerc.json", []byte(customManagerSettings(
		customManagerEntryForFile(false, "first", ".*tools", "v(?P<version>[0-9]+)"),
		customManagerEntryForFile(true, "second", ".*tools", "v(?P<version>[0-9]+)"),
	)))
	writeFile(t, "nested/dir/tools", []byte("v1"))
	writeFile(t, "tools", []byte("v2 v2"))
	testGit(t, "add", "nested/dir/tools", "tools")
	if err := os.Rename("nested/dir", "private"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, "private/tools", []byte("v987654"))
	if err := os.Symlink("../private", "nested/dir"); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	var out, diag bytes.Buffer
	code := Run(t.Context(), []string{"config", "preview"}, &out, &diag)
	if code != 0 || diag.Len() != 0 || strings.Contains(out.String(), "987654") || strings.Contains(out.String(), "private") {
		t.Fatal("preview failed or disclosed redirected data")
	}
	for _, name := range []string{"first", "second"} {
		if !strings.Contains(out.String(), `"`+name+`" "nested/dir/tools": coverage incomplete`) ||
			!strings.Contains(out.String(), `"`+name+`" "tools": "2" × 2`) {
			t.Fatalf("missing coverage for %s: %s", name, out.String())
		}
	}
	if strings.Count(out.String(), "Possible overlap") != 1 || !strings.Contains(out.String(), `Possible overlap in "tools": "first", "second"`) {
		t.Fatalf("unexpected overlap: %s", out.String())
	}
}

func TestPreviewFileFailurePreservesIndependentResults(t *testing.T) {
	initTestRepository(t)
	writeFile(t, ".veerc.json", []byte(customManagerSettings(
		customManagerEntryForFile(false, "first", ".*tools", "v(?P<version>[0-9]+)"),
		customManagerEntryForFile(true, "second", ".*tools", "v(?P<version>[0-9]+)"),
	)))
	writeFile(t, "a-tools", []byte("v7 v7"))
	writeFile(t, "deleted-tools", []byte("v9"))
	testGit(t, "add", "a-tools", "deleted-tools")
	if err := os.Remove("deleted-tools"); err != nil {
		t.Fatal(err)
	}
	// Git can store a name too long for the filesystem, even as root.
	long := strings.Repeat("z", 4096) + "-tools"
	id := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", ":a-tools")))
	testGit(t, "update-index", "--add", "--cacheinfo", "100644,"+id+","+long)
	var out, diag bytes.Buffer
	code := Run(t.Context(), []string{"config", "preview"}, &out, &diag)
	if code != 0 || diag.Len() != 0 {
		t.Fatalf("preview failed: exit %d, stderr length %d", code, diag.Len())
	}
	for _, name := range []string{"first", "second"} {
		if !strings.Contains(out.String(), `"`+name+`" "a-tools": "7" × 2`) ||
			!strings.Contains(out.String(), `"`+name+`" "`+long+`": coverage incomplete (cannot read file)`) {
			t.Fatalf("missing observations for %s", name)
		}
	}
	if !strings.Contains(out.String(), `Possible overlap in "a-tools": "first", "second"`) ||
		strings.Contains(out.String(), "deleted-tools") || strings.Contains(out.String(), "lstat") {
		t.Fatal("lost overlap, included deleted file or exposed filesystem details")
	}
}

func TestPreviewFatalErrors(t *testing.T) {
	t.Chdir(t.TempDir())
	installGitWrapper(t, "exit 99")
	for _, settings := range []string{"{", customManagerSettings(validRule)} {
		writeFile(t, ".veerc.json", []byte(settings))
		var out, diag bytes.Buffer
		code := Run(t.Context(), []string{"config", "preview"}, &out, &diag)
		if code != 1 || out.Len() != 0 || diag.Len() == 0 {
			t.Errorf("exit %d stdout %q stderr %q", code, out.String(), diag.String())
		}
	}
	writeFile(t, ".veerc.json", []byte("{}"))
	var diag bytes.Buffer
	if code := Run(t.Context(), []string{"config", "preview"}, &shortFailWriter{}, &diag); code != 1 {
		t.Errorf("writer failure returned %d", code)
	}
}

func TestConfigShow(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	const defaults = "Built-in checks: gomod.requirements, npm.dependencies, mise.tools"
	for _, tc := range []struct{ raw, want string }{
		{"{}", defaults + "\nNo custom managers configured\n"},
		{
			`{"managers":{
				"mise":{"minVersion":{"enabled":true},"taskTools":{"enabled":true},"lockfile":{"enabled":true}},
				"github-actions":{"step":{"enabled":true}},
				"dockerfile":{"baseImage":{"enabled":true}}
			}}`,
			defaults + ", mise.minimum, mise.task-tools, mise.lockfile, github-actions.step, dockerfile.base-image\nNo custom managers configured\n",
		},
		{`{"managers":{"mise":{"lockfile":{"enabled":true,"directories":["sub/","sub"]}}},"customManagers":[` + validRule + `]}`, defaults + ", mise.lockfile\nmise.lock directory: \"sub\"\nCustom manager: \"node\" (regex)\n"},
	} {
		writeFile(t, ".veerc.json", []byte(tc.raw))
		var out, diag bytes.Buffer
		args := []string{"config", "show"}
		if code := Run(t.Context(), args, &out, &diag); code != 0 || out.String() != tc.want || diag.Len() != 0 {
			t.Fatalf("%d %q %q", code, out.String(), diag.String())
		}
		if Run(t.Context(), args, &shortFailWriter{}, &diag) != 1 {
			t.Fatal("ignored write failure")
		}
	}
}

func TestConfigShowSortsBeforeQuoting(t *testing.T) {
	settings, err := parseSettings(customManagerSettings(
		customManagerEntryForFile(false, "A", "tools", "v(?P<version>1)"),
		customManagerEntryForFile(false, `\"`, "tools", "v(?P<version>1)"),
	))
	if err != nil {
		t.Fatal(err)
	}
	if got := settings.summary(); !strings.HasSuffix(got, `Custom manager: "\"" (regex)
Custom manager: "A" (regex)
`) || settings.customManagers[0].Name != "A" {
		t.Fatalf("wrong order or mutated settings: %s", got)
	}
}
