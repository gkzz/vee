package custommanager

import (
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	const pattern = "(?P<version>[0-9]+)"
	for _, tc := range []struct {
		rule  Rule
		field string
	}{
		{Rule{"second", Regex, ".*", "(a)(?<version>b)(?P<extra>c)"}, ""},
		{Rule{"second", "", ".*", pattern}, "customType"},
		{Rule{"second", "private", ".*", pattern}, "customType"},
		{Rule{"", Regex, ".*", pattern}, "name"},
		{Rule{"first", Regex, ".*", pattern}, "name"},
		{Rule{"second", Regex, "private[", pattern}, "filePattern"},
		{Rule{"second", Regex, ".*", "private("}, "matchPattern"},
		{Rule{"second", Regex, "(?P<version>a)", "(?P<Version>private)"}, "matchPattern"},
		{Rule{"second", Regex, ".*", pattern + pattern}, "matchPattern"},
	} {
		_, err := Compile([]Rule{{"first", Regex, ".*", pattern}, tc.rule})
		if tc.field == "" {
			if err != nil {
				t.Fatal(err)
			}
		} else if err == nil || !strings.Contains(err.Error(), "customManagers[1]."+tc.field) || strings.Contains(err.Error(), "private") {
			t.Errorf("expected a private diagnostic for %s, got %v", tc.field, err)
		}
	}
}

func TestFileMatcher(t *testing.T) {
	match, err := CompileFileMatcher(`ci|ci\.ya?ml|\.github/workflows/ci\.ya?ml`)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"ci", "ci.yml", ".github/workflows/ci.yaml"} {
		if !match(path) {
			t.Errorf("missed %q", path)
		}
	}
	for _, path := range []string{"app/ci.yml", "ci.yaml.bak", ".github/workflows/ci.yml.old"} {
		if match(path) {
			t.Errorf("partial match for %q", path)
		}
	}
	if _, err := CompileFileMatcher("private["); err == nil || strings.Contains(err.Error(), "private") {
		t.Errorf("expected a redacted pattern error, got %v", err)
	}
}
