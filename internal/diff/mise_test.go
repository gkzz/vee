package diff

import (
	"strings"
	"testing"
)

func compareMise(t *testing.T, old, next string) (Result, error) {
	t.Helper()
	const p = "apps/.mise.toml"
	return (Options{}).Compare(Inventory{p: {old, true}}, Inventory{p: {next, true}}, []string{p}, func(id string) (string, error) { return id, nil })
}

func TestMiseDecoded(t *testing.T) {
	r, e := compareMise(t, `tools."a.b:c/d"='go'
tools.x=""`, `[tools]
"a.b:c/d"="g\u006f"
min_version=""`)
	if e != nil || len(r.Requirements) != 2 || r.Requirements[0].Module != "min_version" || r.Requirements[0].AfterType != "tools" || r.Requirements[1].BeforeType != "tools" {
		t.Fatal(r, e)
	}
}

func TestMiseEquivalentToolForms(t *testing.T) {
	forms := []string{
		"tools.node='22'",
		"tools.node={version='22'}",
		"tools.node={version='22', minimum_release_age='14d'}",
		"tools.node={version='22', minimum_release_age='7d'}",
		"[tools.node]\nversion='22'",
		"tools.node.version='22'",
	}
	for _, before := range forms {
		for _, after := range forms {
			result, err := compareMise(t, before, after)
			if err != nil || len(result.Requirements) != 0 || len(result.ComparisonIssues) != 0 {
				t.Errorf("%q to %q: %+v, %v", before, after, result, err)
			}
		}
	}
}

func TestMiseToolTableChanges(t *testing.T) {
	const old = "tools.node={version='22', minimum_release_age='14d'}"
	const next = "[tools.node]\nversion='23'\nminimum_release_age='7d'"
	for _, tc := range []struct {
		name, before, after string
		want                RequirementChange
	}{
		{"add empty", "", "tools.node.version=''", RequirementChange{AfterType: "tools"}},
		{"remove", old, "", RequirementChange{BeforeType: "tools", Before: "22"}},
		{"change version and policy", old, next, RequirementChange{BeforeType: "tools", AfterType: "tools", Before: "22", After: "23"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := compareMise(t, tc.before, tc.after)
			want := tc.want
			want.Path, want.Module = "apps/.mise.toml", "node"
			if err != nil || len(result.ComparisonIssues) != 0 || len(result.Requirements) != 1 || result.Requirements[0] != want {
				t.Fatalf("got %+v, %v, want %+v", result, err, want)
			}
		})
	}
}

func TestMiseUnsupportedToolTableTransitions(t *testing.T) {
	const supported = "tools.node={version='22'}\ntools.go='1'"
	for _, table := range []string{
		"{}", "{minimum_release_age='secret'}", "{version=22}", "{version=['secret']}",
		"{version='22', minimum_release_age=14}", "{version='22', backend='secret'}",
		"{version='22', minimum_release_age='14d', extra='secret'}",
	} {
		unsupported := "tools.node=" + table + "\ntools.go='2'"
		for _, pair := range [][2]string{{supported, unsupported}, {unsupported, supported}} {
			result, err := compareMise(t, pair[0], pair[1])
			issues := result.ComparisonIssues["apps/.mise.toml"]
			if err != nil || len(result.Requirements) != 0 || len(issues) != 1 ||
				issues[0].Code != "unsupportedMiseDeclaration" || strings.Contains(issues[0].Message, "secret") {
				t.Errorf("%q to %q: %+v, %v", pair[0], pair[1], result, err)
			}
		}
	}
}

func TestMiseUnsupported(t *testing.T) {
	for _, v := range []string{"[]", "{version=1}", "[1,2]", "[{version='1'}]"} {
		r, e := compareMise(t, "tools.z="+v+"\ntools.x='1'", "tools.a=[]\ntools.z="+v)
		issues := r.ComparisonIssues["apps/.mise.toml"]
		if e != nil || len(r.Requirements) != 0 || len(issues) != 2 || !strings.Contains(issues[0].Message, "tools.a") || !strings.Contains(issues[1].Message, "tools.z") {
			t.Fatal(r, e)
		}
	}
}

func TestMiseFatal(t *testing.T) {
	for _, v := range []string{"[", "tools.a=1", "tools=true", "tools.a='a'\ntools.a='b'", "\xff", "tools.a=[]\ntools.b=false"} {
		_, e := compareMise(t, "[tools.a]", v)
		if e == nil || !strings.Contains(e.Error(), "after") || !strings.Contains(e.Error(), "apps/.mise.toml") {
			t.Errorf("%q: %v", v, e)
		}
	}
}

func TestMiseIgnoresOtherFields(t *testing.T) {
	result, err := compareMise(t, "tools.go='company'", `min_version="2.0.0"
tools.go="company"
alias.go.versions.company="1.27.4"
tasks.build.tools.go="1.20.0"
settings.verbose=true`)
	if err != nil || len(result.Requirements)+len(result.ComparisonIssues) != 0 {
		t.Fatal(result, err)
	}
}

func TestMiseMove(t *testing.T) {
	file := Entry{"same", true}
	r, err := (Options{}).Compare(Inventory{"mise.toml": file}, Inventory{".mise.toml": file}, []string{"mise.toml", ".mise.toml"}, func(string) (string, error) { return "tools.node='lts'", nil })
	if err != nil || len(r.Requirements) != 2 || r.Requirements[0].AfterType != "" || r.Requirements[1].BeforeType != "" {
		t.Fatal(r, err)
	}
}

func TestMisePathBarriers(t *testing.T) {
	const p = ".config/mise/config.toml"
	for _, tt := range []struct{ name, code string }{{p, "nonRegularManifest"}, {".config", "manifestAbsenceUnverified"}} {
		result, err := (Options{}).Compare(Inventory{tt.name: {"blocked", false}}, Inventory{p: {"after", true}}, []string{p}, func(id string) (string, error) {
			if id != "after" {
				t.Fatalf("unexpected read %s", id)
			}
			return "tools.go='1.0.0'", nil
		})
		issues := result.ComparisonIssues[p]
		if err != nil || len(result.Requirements) != 0 || len(issues) != 1 || issues[0].Code != tt.code {
			t.Fatal(result, err)
		}
	}
}

func TestMiseInvalidTOML(t *testing.T) {
	for _, raw := range []string{"tools.a='1'\n[tools]\nb='2'", "[env]\nTOKEN = privateExampleValue"} {
		result, err := compareMise(t, "", raw)
		if err == nil || len(result.Requirements) != 0 || strings.Contains(err.Error(), "privateExampleValue") || !strings.Contains(err.Error(), "line 2") {
			t.Errorf("unexpected result %v error %v", result, err)
		}
	}
}

func TestMiseMinimumIndependentOfToolKey(t *testing.T) {
	const name = ".config/mise/config.toml"
	const previous = "min_version = 1\ntools.min_version = '1.0.0'"
	const next = "min_version = ''\ntools.min_version = '2.0.0'"
	for _, enabled := range []bool{false, true} {
		opts := Options{MiseMinVersion: enabled}
		result, err := opts.Compare(Inventory{name: {previous, true}}, Inventory{name: {next, true}}, []string{name}, func(id string) (string, error) { return id, nil })
		if err != nil || len(result.Requirements) != 1 || result.Requirements[0].Module != "min_version" || result.Requirements[0].AfterType != "tools" {
			t.Fatalf("enabled=%v changes=%+v err=%v", enabled, result, err)
		}
		issues := result.ComparisonIssues[name]
		if enabled && (len(issues) != 1 || issues[0].Code != "unsupportedMiseMinVersion") || !enabled && len(issues) != 0 {
			t.Fatalf("enabled=%v issues=%+v", enabled, issues)
		}
	}
}
