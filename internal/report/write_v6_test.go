package report

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestV6WriterFixtures(t *testing.T) {
	for _, dir := range []string{"complete", "incomplete"} {
		files, err := filepath.Glob("../cli/testdata/v6/" + dir + "/*.json")
		if err != nil || len(files) == 0 {
			t.Fatalf("fixtures: %v", err)
		}
		for _, file := range files {
			t.Run(filepath.Base(file), func(t *testing.T) {
				input, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				r, err := ReadV6(input)
				if err != nil {
					t.Fatal(err)
				}
				output, err := r.JSONV6()
				if err != nil {
					t.Fatal(err)
				}
				var want, got any
				if err := json.Unmarshal(input, &want); err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal([]byte(output), &got); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(want, got) {
					t.Fatalf("changed wire data: %s", output)
				}
				replay, err := ReadV6([]byte(output))
				if err != nil || r.Text() != replay.Text() {
					t.Fatalf("replay mismatch: %v", err)
				}
				switch filepath.Base(file) {
				case "fixed.json", "empty-group.json":
					if !strings.Contains(replay.Text(), "Mise lock mode: fixed\n") {
						t.Fatal(replay.Text())
					}
				case "expanded-empty.json", "directories-empty.json", "mixed.json":
					if !strings.Contains(replay.Text(), "Mise lock mode: expanded\n") {
						t.Fatal(replay.Text())
					}
				}
				again, err := replay.JSONV6()
				if err != nil || again != output || !bytes.HasSuffix([]byte(output), []byte("\n")) {
					t.Fatalf("unstable output: %v", err)
				}
			})
		}
	}
}

func TestV6WriterRejectsInvalidReports(t *testing.T) {
	data, err := os.ReadFile("../cli/testdata/v6/incomplete/mixed.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		mutate func(*Report)
	}{
		{"missing scope", func(r *Report) { r.Replay = nil }},
		{"legacy", func(r *Report) { r.SchemaVersion = 5 }},
		{"unknown check", func(r *Report) { r.Replay.Enabled = append(r.Replay.Enabled, "future.tool") }},
		{"invalid UTF-8", func(r *Report) { r.Diagnostics[0].Message = "\xff" }},
		{"wrong declaration", func(r *Report) { r.Changes[0].After.DepType = "minimum" }},
		{"misplaced task", func(r *Report) { r.Changes[1].Task = r.Changes[0].Task }},
		{"missing owner", func(r *Report) { r.Diagnostics[0].Context = nil }},
		{"contradictory status", func(r *Report) { r.Complete = true }},
		{"invalid image", func(r *Report) { r.Changes[2].AfterImage.Tag = "other" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := ReadV6(data)
			if err != nil {
				t.Fatal(err)
			}
			tc.mutate(&r)
			if output, err := r.JSONV6(); err == nil || output != "" {
				t.Fatalf("expected rejection, got %q, %v", output, err)
			}
		})
	}
}

func TestV6EmptyPairsRequireExpandedScope(t *testing.T) {
	for _, name := range []string{"defaults", "fixed", "expanded-empty"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile("../cli/testdata/v6/complete/" + name + ".json")
			if err != nil {
				t.Fatal(err)
			}
			r, err := ReadV6(data)
			if err != nil {
				t.Fatal(err)
			}
			r.MisePairs = []MisePair{}
			output, err := r.JSONV6()
			if name == "expanded-empty" {
				if err != nil || output == "" {
					t.Fatalf("expanded: %v", err)
				}
			} else if err == nil || output != "" {
				t.Fatal("accepted expanded pairs outside expanded scope")
			}
		})
	}
}

func TestV6WriterReplayBoundary(t *testing.T) {
	r := Report{SchemaVersion: 6, Replay: &ReplayScope{Enabled: []string{goCheck, npmCheck, "mise.tools"}}, Diagnostics: []Diagnostic{{PackageFile: "go.mod", Code: "nonRegularManifest", Message: "Not regular.", Context: &DiagnosticContext{Check: goCheck}}}}
	for _, complete := range []bool{false, true} {
		if complete {
			r.Diagnostics = nil
			r.Complete = true
		}
		doc, err := r.JSONV6()
		if err != nil {
			t.Fatal(err)
		}
		if got, err := r.jsonV6(len(doc)); err != nil || got != doc {
			t.Fatalf("exact limit: %v", err)
		}
		for n := 1; n <= 3; n++ {
			if got, err := r.jsonV6(len(doc) - n); err == nil || !strings.Contains(err.Error(), "replay limit") || got != "" {
				t.Errorf("complete=%v, %d bytes over limit: got %d bytes, %v", complete, n, len(got), err)
			}
		}
	}
}
