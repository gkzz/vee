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
		err := Validate([]Rule{{"first", Regex, ".*", pattern}, tc.rule})
		if tc.field == "" {
			if err != nil {
				t.Fatal(err)
			}
		} else if err == nil || !strings.Contains(err.Error(), "customManagers[1]."+tc.field) || strings.Contains(err.Error(), "private") {
			t.Errorf("expected a private diagnostic for %s, got %v", tc.field, err)
		}
	}
}
