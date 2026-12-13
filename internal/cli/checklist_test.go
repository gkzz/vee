package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestChecklistAllowed(t *testing.T) {
	testRepository(t)
	t.Setenv("GOPRIVATE", "")
	render := func(format string) string {
		t.Helper()
		var out bytes.Buffer
		client := &fakeOnlineOSVClient{}
		args := []string{"review", "--staged", "--format", format, "--allow-osv", "--allow-osv-target", "example.org/lib@v1.0.0", "--allow-osv-target", "example.org/lib@v1.1.0"}
		if status := run(context.Background(), args, &out, &out, time.Now(), client); status != 0 || len(client.batches) != 1 {
			t.Fatalf("status %d batches %d: %s", status, len(client.batches), out.String())
		}
		return out.String()
	}
	var report struct {
		Decision  string
		Checklist []struct {
			Index         *int `json:"change_index"`
			Kind, Message string
			Fields        []string
		}
	}
	if err := json.Unmarshal([]byte(render("json")), &report); err != nil {
		t.Fatal(err)
	}
	if report.Decision != "ALLOW" || len(report.Checklist) != 1 {
		t.Fatalf("unexpected report %+v", report)
	}
	item := report.Checklist[0]
	if item.Index == nil || *item.Index != 0 || item.Kind != "supporting_gaps" || !slices.Equal(item.Fields, []string{"go_requirements", "retraction", "version_metadata", "release_notes"}) {
		t.Fatalf("unexpected links %+v", item)
	}
	text := render("text")
	for _, want := range []string{"Suggested checks", "go.mod", "example.org/lib@v1.1.0", item.Message, strings.Join(item.Fields, ", "), "ALLOW\n"} {
		if want == "" || !strings.Contains(text, want) {
			t.Fatalf("missing %q in %s", want, text)
		}
	}
}
