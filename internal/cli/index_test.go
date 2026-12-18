package cli

import (
	"os"
	"testing"
)

func TestNestedDiffIgnoresIntentToAdd(t *testing.T) {
	testRepository(t)
	if err := os.Mkdir("nested", 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, "nested/go.mod", []byte("invalid unstaged manifest"))
	if err := os.Symlink("missing", "nested/go.work"); err != nil {
		t.Fatal(err)
	}
	testGit(t, "add", "-N", "nested/go.mod", "nested/go.work")
	t.Setenv("GIT_LITERAL_PATHSPECS", "1")
	const want = "go.mod\n  ↑ example.org/lib  v1.0.0 → v1.1.0\n\n1 changed requirement\n"
	checkDiff(t, 0, want)
	t.Chdir("nested")
	checkDiff(t, 0, want)
}
