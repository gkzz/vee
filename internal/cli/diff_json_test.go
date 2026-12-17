package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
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
			diagnostic: "Cannot compare staged requirements",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			testRepository(t)
			writeFile(t, "go.mod", []byte(test.mod))
			testGit(t, "add", "go.mod")

			var stdout, stderr bytes.Buffer
			code := Run(t.Context(), []string{"diff", "--staged", "--format", "json"}, &stdout, &stderr, time.Time{})
			if code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), test.diagnostic) {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
			}
		})
	}
}

func TestDiffJSONIgnoresInvalidUTF8PathAbsentFromReport(t *testing.T) {
	testRepository(t)
	writeFile(t, "go.mod", []byte("module example.org/project\nrequire example.org/lib v1.2.0\n"))
	const dir = "unreported-\xff"
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir+"/go.mod", []byte("module example.org/other\n"))
	testGit(t, "add", ".")

	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), []string{"diff", "--staged", "--format", "json"}, &stdout, &stderr, time.Time{})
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
	code := Run(t.Context(), []string{"diff", "--staged", "--format", "json"}, writer, &stderr, time.Time{})
	if code != 1 || writer.wrote != writer.limit || !strings.Contains(stderr.String(), "injected write failure") {
		t.Fatalf("exit %d, wrote %d bytes, stderr %q", code, writer.wrote, stderr.String())
	}
}
