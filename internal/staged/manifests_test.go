package staged

import "testing"

func TestModuleIdentity(t *testing.T) {
	for _, tc := range []struct{ name, raw, want string }{
		{"plain", "module example.org/app\n", "example.org/app"},
		{"quoted", "module \"example.org/app\"\n", "example.org/app"},
		{"block", "module (\n\texample.org/app\n)\n", "example.org/app"},
		{"block path resembles directive", "module (\n\trequire // path\n)\n", "require"},
		{"CRLF and comments", "// header\r\n\tmodule\t\"example.org/app\" // comment\r\n", "example.org/app"},
		{"malformed requirement", "require broken\nmodule example.org/app\n", "example.org/app"},
		{"malformed go", "go invalid\nmodule example.org/app\n", "example.org/app"},
		{"malformed retract", "retract invalid\nmodule example.org/app\n", "example.org/app"},
		{"malformed ignore", "ignore a b\nmodule example.org/app\n", "example.org/app"},
		{"duplicate", "module example.org/app\nmodule example.org/app\n", ""},
		{"missing", "go 1.26.0\n", ""},
		{"broken syntax", "module (\nexample.org/app\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := moduleIdentity(tc.raw, "go.mod"); got != tc.want {
				t.Fatalf("moduleIdentity = %q, want %q", got, tc.want)
			}
		})
	}
}
