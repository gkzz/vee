package cli

import (
	"bytes"
	"os"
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
		if _, err := resolveSettings(diff.Options{}, raw); err == nil || err.Error() != "customManagers are not supported by diff yet" {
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
	if _, err := resolveSettings(diff.Options{}, `{"customManagers":[`+validRule+`]}`); err == nil || !strings.Contains(err.Error(), "not supported") {
		t.Fatalf("unexpected comparison result: %v", err)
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
		if code := Run(t.Context(), []string{"diff", mode, "--config"}, &out, &diag); code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), "customManagers are not supported") {
			t.Fatalf("%s: exit %d stdout %q stderr %q", mode, code, out.String(), diag.String())
		}
	}
}
