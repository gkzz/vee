package report

import (
	"encoding/json"
	"maps"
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

func TestCustomRecordRoundTripAndValidation(t *testing.T) {
	original := CustomChange{Path: "tools/versions.txt", Name: "runtime", Before: map[string]int{"1.0": 2}, After: map[string]int{"2.0": 1, "3.0": 1}}
	encoded, err := json.Marshal(customRecord(original))
	if err != nil {
		t.Fatal(err)
	}
	got, err := readCustomRecord(encoded)
	if err != nil || got.Path != original.Path || got.Name != original.Name || !maps.Equal(got.Before, original.Before) || !maps.Equal(got.After, original.After) {
		t.Fatalf("round trip %+v, %v", got, err)
	}
	for _, data := range []string{
		`{"packageFile":"tools","name":"runtime","before":{"":1},"after":{}}`,
		`{"packageFile":"tools","name":"runtime","before":{"1":10000,"2":1},"after":{}}`,
		`{"packageFile":"dir\\tools","name":"runtime","before":{"1":1},"after":{}}`,
		`{"packageFile":"../tools","name":"runtime","before":{},"after":{}}`,
		`{"packageFile":"tools","name":"","before":{},"after":{}}`,
		`{"packageFile":"tools","name":"runtime","before":{"1.0":0},"after":{}}`,
		`{"packageFile":"tools","name":"runtime","before":null,"after":{}}`,
		`{"packageFile":"tools","name":"runtime","before":{},"after":{},"pattern":"secret"}`,
	} {
		if _, err := readCustomRecord([]byte(data)); err == nil {
			t.Errorf("accepted invalid record %s", data)
		}
	}
}
