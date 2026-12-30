package customrules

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
		{Rule{"second", ".*", "(a)(?<version>b)(?P<extra>c)"}, ""},
		{Rule{"", ".*", pattern}, "name"},
		{Rule{"first", ".*", pattern}, "name"},
		{Rule{"second", "private[", pattern}, "filePattern"},
		{Rule{"second", ".*", "private("}, "matchPattern"},
		{Rule{"second", "(?P<version>a)", "(?P<Version>private)"}, "matchPattern"},
		{Rule{"second", ".*", pattern + pattern}, "matchPattern"},
	} {
		err := Validate([]Rule{{"first", ".*", pattern}, tc.rule})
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
