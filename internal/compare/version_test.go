package compare

import (
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/diff"
	"github.com/gkzz/vee/internal/report"
)

func TestClassifyVersionChange(t *testing.T) {
	long := strings.Repeat("9", 80)
	for _, tt := range []struct {
		name, path, before, after string
		want                      report.VersionChange
	}{
		{"gomod upgrade", "go.mod", "v1.0.0", "v1.1.0", report.VersionUpgrade},
		{"gomod downgrade", "go.mod", "v1.1.0", "v1.0.0", report.VersionDowngrade},
		{"gomod equal precedence", "go.mod", "v1.0.0+first", "v1.0.0+second", report.VersionEqualPrecedence},
		{"gomod invalid semver", "go.mod", "v0.0.0-01", "v1.0.0", report.VersionUnknown},
		{"unchanged", "go.mod", "v1.0.0", "v1.0.0", report.VersionUnchanged},
		{"npm exact triple downgrade", "package.json", "2.10.0", "2.9.0", report.VersionDowngrade},
		{"npm large exact triple", "package.json", long + ".0.0", "1" + long + ".0.0", report.VersionUpgrade},
		{"npm empty", "package.json", "", "2.0.0", report.VersionUnknown},
		{"npm one component", "package.json", "1", "2.0.0", report.VersionUnknown},
		{"npm two components", "package.json", "1.2", "2.0.0", report.VersionUnknown},
		{"npm leading zero", "package.json", "01.2.3", "1.2.4", report.VersionUnknown},
		{"npm trailing space", "package.json", "1.2.3 ", "1.2.3", report.VersionUnknown},
		{"npm prefixed semver", "package.json", "v1.2.3", "2.0.0", report.VersionUnknown},
		{"npm prerelease", "package.json", "1.2.3-beta", "2.0.0", report.VersionUnknown},
		{"npm build metadata", "package.json", "1.2.3+build", "2.0.0", report.VersionUnknown},
		{"npm range", "package.json", "~1.2.3", "2.0.0", report.VersionUnknown},
		{"npm workspace", "package.json", "workspace:*", "2.0.0", report.VersionUnknown},
		{"npm local file", "package.json", "file:../lib", "2.0.0", report.VersionUnknown},
		{"npm tag", "package.json", "latest", "2.0.0", report.VersionUnknown},
		{"mise exact triple downgrade", "mise.toml", "2.10.0", "2.9.0", report.VersionDowngrade},
		{"mise large exact triple", "mise.toml", long + ".0.0", "1" + long + ".0.0", report.VersionUpgrade},
		{"mise leading zero", "mise.toml", "01.2.3", "1.2.4", report.VersionUnknown},
		{"mise trailing space", "mise.toml", "1.2.3 ", "1.2.3", report.VersionUnknown},
		{"mise aliases", "mise.toml", "lts", "latest", report.VersionUnknown},
		{"mise named versions", "mise.toml", "temurin-21", "temurin-25", report.VersionUnknown},
		{"mise prefixed semver", "mise.toml", "v1.0.0", "v2.0.0", report.VersionUnknown},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := classifyVersionChange(diff.RequirementChange{Path: tt.path, Before: tt.before, After: tt.after})
			if got != tt.want {
				t.Errorf("classifyVersionChange(%q to %q) = %s, want %s", tt.before, tt.after, got, tt.want)
			}
		})
	}
}
