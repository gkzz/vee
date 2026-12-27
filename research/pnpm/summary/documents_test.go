package main

import (
	"os"
	"strings"
	"testing"
)

func TestDocumentCoverage(t *testing.T) {
	data, err := os.ReadFile("../testdata/documents/pnpm-lock.yaml")
	if err != nil {
		t.Fatal(err)
	}
	// Split only this controlled fixture to demonstrate what a partial read loses.
	boot, project, ok := strings.Cut(string(data), "\n---\n")
	if !ok {
		t.Fatal("missing fixture boundary")
	}
	newBoot := strings.ReplaceAll(boot, "12.1.0", "12.2.0")
	newProject := strings.ReplaceAll(project, "1.0.0", "2.0.0")
	if newBoot == boot || newProject == project {
		t.Fatal("fixture must exercise changes to both documents")
	}
	for _, part := range []string{boot, project} {
		if got := summary(compare([]byte(part), []byte(part)), false); got != "Root pnpm lockfile unchanged." {
			t.Fatalf("isolated document: %q", got)
		}
	}
	if got := compare([]byte(project), []byte(newProject)); got.status != "compared" || got.direct != 1 {
		t.Fatalf("isolated project change: %+v", got)
	}

	for name, head := range map[string]string{
		"identical":        string(data),
		"boot only":        newBoot + "\n---\n" + project,
		"project only":     boot + "\n---\n" + newProject,
		"reversed":         project + "\n" + boot,
		"two projects":     project + "---\n" + project,
		"empty second":     project + "---\n",
		"malformed second": project + "---\n[",
		"third document":   string(data) + "---\n{}\n",
	} {
		t.Run(name, func(t *testing.T) {
			for _, pair := range [][2][]byte{{data, []byte(head)}, {[]byte(project), []byte(head)}, {[]byte(head), []byte(project)}} {
				got := compare(pair[0], pair[1])
				for _, counts := range []bool{false, true} {
					if got.status != "unsupported" || summary(got, counts) != "Unsupported pnpm lockfile input." {
						t.Fatalf("counts=%t: %+v", counts, got)
					}
				}
			}
		})
	}
}
