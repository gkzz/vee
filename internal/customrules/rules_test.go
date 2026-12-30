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
