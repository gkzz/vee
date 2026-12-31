package report

import (
	"strings"
	"testing"
)

func TestCustomTextOnly(t *testing.T) {
	r := Report{Complete: true, Custom: &CustomResults{}}
	for _, encode := range []func() (string, error){r.JSON, r.JSONV6} {
		if out, err := encode(); err != ErrCustomJSON || out != "" {
			t.Fatalf("empty custom scope: %q, %v", out, err)
		}
	}
	r.Custom.Changes = []CustomChange{{Path: "tools", Name: "test\nmanager", After: map[string]int{"z": 1, "a\n": 2}}}
	out := r.Text()
	for _, want := range []string{`custom manager "test\nmanager"`, `before: none`, `after: "a\n" × 2, "z" × 1`, "1 custom manager result"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %q", want, out)
		}
	}
}
