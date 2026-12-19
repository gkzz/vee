package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

func TestDiffJSONRejectsInvalidUTF8DependencyValues(t *testing.T) {
	tests := []struct {
		name       string
		mod        string
		diagnostic string
	}{
		{
			name:       "dependency name",
			mod:        "module example.org/project\nrequire \"example.org/\\xff\" v1.0.0\nrequire \"example.org/\\xfe\" v1.0.0\n",
			diagnostic: "invalid UTF-8",
		},
		{
			name:       "version",
			mod:        "module example.org/project\nrequire example.org/lib \"v1.0." + string([]byte{0xff}) + "\"\n",
			diagnostic: "Cannot compare staged dependency declarations",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			testRepository(t)
			writeFile(t, "go.mod", []byte(test.mod))
			testGit(t, "add", "go.mod")

			var stdout, stderr bytes.Buffer
			code := Run(t.Context(), []string{"diff", "--staged", "--format", "json"}, &stdout, &stderr)
			if code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), test.diagnostic) {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
			}
		})
	}
}

// Git can store path bytes that the host filesystem rejects. Feed the raw
// name to the index without creating a worktree entry or passing it in argv.
func stageInvalidUTF8Manifest(t *testing.T, mode, content string) {
	t.Helper()
	hash := exec.Command("git", "hash-object", "-w", "--stdin")
	hash.Stdin = strings.NewReader(content)
	oid, err := hash.Output()
	if err != nil {
		t.Fatal(err)
	}
	const name = "invalid-\xff/go.mod"
	update := exec.Command("git", "-c", "core.hooksPath=/dev/null", "update-index", "-z", "--index-info")
	update.Stdin = strings.NewReader(mode + " " + strings.TrimSpace(string(oid)) + "\t" + name + "\x00")
	if out, err := update.CombinedOutput(); err != nil {
		t.Fatalf("update-index: %v: %s", err, out)
	}
	if !bytes.Contains(revisionGitOutput(t, "ls-files", "-z"), []byte(name+"\x00")) {
		t.Fatal("invalid UTF-8 path missing from index")
	}
}

func TestDiffJSONIgnoresInvalidUTF8PathAbsentFromReport(t *testing.T) {
	testRepository(t)
	writeFile(t, "go.mod", []byte("module example.org/project\nrequire example.org/lib v1.2.0\n"))
	testGit(t, "add", "go.mod")
	stageInvalidUTF8Manifest(t, "100644", "module example.org/other\n")

	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), []string{"diff", "--staged", "--format", "json"}, &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	var report struct {
		Complete bool `json:"complete"`
		Changes  []struct {
			Manifest string `json:"manifest"`
		} `json:"changes"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if !report.Complete || len(report.Changes) != 1 || report.Changes[0].Manifest != "go.mod" {
		t.Fatalf("unexpected report: %s", stdout.String())
	}
}

type shortFailWriter struct {
	limit int
	wrote int
}

func (w *shortFailWriter) Write(p []byte) (int, error) {
	remaining := w.limit - w.wrote
	if remaining <= 0 {
		return 0, fmt.Errorf("injected write failure")
	}
	n := len(p)
	if n > remaining {
		n = remaining
	}
	w.wrote += n
	if n != len(p) {
		return n, fmt.Errorf("injected write failure")
	}
	return n, nil
}

func TestDiffJSONMidWriteFailure(t *testing.T) {
	testRepository(t)
	writer := &shortFailWriter{limit: 12}
	var stderr bytes.Buffer
	code := Run(t.Context(), []string{"diff", "--staged", "--format", "json"}, writer, &stderr)
	if code != 1 || writer.wrote != writer.limit || !strings.Contains(stderr.String(), "injected write failure") {
		t.Fatalf("exit %d, wrote %d bytes, stderr %q", code, writer.wrote, stderr.String())
	}
}
