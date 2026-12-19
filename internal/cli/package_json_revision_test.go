package cli

import (
	"strings"
	"testing"
)

func TestPackageJSONRevisionInvalidOnEitherSide(t *testing.T) {
	initTestRepository(t)
	const valid = `{"dependencies":{"foo":"1.0.0"}}`
	for _, step := range []struct{ name, contents string }{
		{"before", valid},
		{"broken", `{"dependencies":`},
		{"after", valid},
	} {
		writeFile(t, "package.json", []byte(step.contents))
		testGit(t, "add", "package.json")
		commitRevision(t, step.name)
		testGit(t, "branch", step.name)
	}
	for _, span := range []string{"before...broken", "broken...after"} {
		for _, format := range []string{"text", "json"} {
			checkRevisionDiff(t, []string{"diff", span, "--format", format}, 1, "", `Cannot compare committed dependency declarations: invalid package.json at "package.json": invalid JSON syntax`)
		}
	}
}

func TestPackageJSONRevisionSymlinkKeepsConfirmedGoChanges(t *testing.T) {
	initTestRepository(t)
	writeRevisionManifest(t, "example.org/lib", "v1.0.0")
	writeFile(t, "package.json", []byte(`{"dependencies":{"foo":"1.0.0"}}`))
	testGit(t, "add", "package.json")
	commitRevision(t, "base")
	testGit(t, "branch", "before")
	writeRevisionManifest(t, "example.org/lib", "v1.1.0")
	// Store a symlink in Git without requiring host symlink permissions.
	writeFile(t, "package.json", []byte("missing-target"))
	blob := strings.TrimSpace(string(revisionGitOutput(t, "hash-object", "-w", "package.json")))
	testGit(t, "update-index", "--cacheinfo", "120000,"+blob+",package.json")
	commitRevision(t, "go update and package symlink")
	checkRevisionDiff(t, []string{"diff", "before...HEAD"}, 1, "Comparison incomplete\n\ngo.mod\n  ↑ example.org/lib  v1.0.0 → v1.1.0\n", "package.json")
	checkRevisionDiff(t, []string{"diff", "before...HEAD", "--format", "json"}, 1,
		`{"schema_version":1,"complete":false,"changes":[{"ecosystem":"go","manifest":"go.mod","name":"example.org/lib","before":"v1.0.0","after":"v1.1.0","kind":"upgrade"}],"diagnostics":[{"manifest":"package.json","code":"non_regular_manifest","message":"not a regular file"}]}`+"\n", "")
}
