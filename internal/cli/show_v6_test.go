package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The directories describe expected v6 outcomes under #317. Both Git modes
// share these saved reports. Until cutover the public reader rejects all v6
// reports at the version check, before it inspects individual records.
func TestShowBeforeV6Cutover(t *testing.T) {
	root, err := filepath.Abs("testdata/v6")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	for _, outcome := range []string{"complete", "incomplete", "invalid"} {
		files, err := filepath.Glob(filepath.Join(root, outcome, "*.json"))
		if err != nil || len(files) == 0 {
			t.Fatalf("missing %s fixtures: %v", outcome, err)
		}
		for _, path := range files {
			t.Run(outcome+"/"+filepath.Base(path), func(t *testing.T) {
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				for _, source := range []string{path, "-"} {
					var out, diag bytes.Buffer
					var input bytes.Reader
					if source == "-" {
						input.Reset(data)
					}
					code := runShow([]string{source}, &input, &out, &diag)
					if code != 1 || out.Len() != 0 || !strings.HasPrefix(diag.String(), "Cannot read report: schemaVersion:") {
						t.Errorf("%s: exit %d, stdout %q, stderr %q", source, code, out.String(), diag.String())
					}
				}
			})
		}
	}
}
