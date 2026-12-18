package cli

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestDiffRejectsEmptyManifestModulePath(t *testing.T) {
	testRepository(t)
	if err := os.Mkdir("new", 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, "new/go.mod", []byte("module \"\"\n"))
	testGit(t, "add", "new/go.mod")
	var stdout, stderr bytes.Buffer
	status := Run(t.Context(), []string{"diff", "--staged", "--format", "json"}, &stdout, &stderr)
	if status != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), `empty module path in "new/go.mod"`) {
		t.Fatalf("status %d, stdout %q, stderr %q", status, stdout.String(), stderr.String())
	}
}
