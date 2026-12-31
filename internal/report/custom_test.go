package report

import (
	"encoding/json"
	"maps"
	"reflect"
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
	item, err := customRecord(original)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(item)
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

func encodedCustomRecords(t *testing.T, results *CustomResults) []raw {
	t.Helper()
	records, err := customRecords(results)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(records)
	if err != nil {
		t.Fatal(err)
	}
	var decoded []raw
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

func TestCustomRecordsRoundTrip(t *testing.T) {
	for _, changes := range [][]CustomChange{
		{},
		{{Path: "tools", Name: "first", Before: map[string]int{"1": 1}, After: map[string]int{"2": 1}}},
		{
			{Path: "tools", Name: "first", Before: map[string]int{"1": 1}, After: map[string]int{"2": 1}},
			{Path: "tools", Name: "second", Before: map[string]int{"3": 2}, After: map[string]int{"4": 2}},
		},
	} {
		original := &CustomResults{Changes: changes}
		got, err := readCustomRecords(encodedCustomRecords(t, original))
		if err != nil || !reflect.DeepEqual(got, original) {
			t.Fatalf("round trip got %#v, err %v, want %#v", got, err, original)
		}
	}
}

func TestCustomRecordsRejectDuplicateAndUnchanged(t *testing.T) {
	base := CustomChange{Path: "tools", Name: "first", Before: map[string]int{"1": 1}, After: map[string]int{"2": 1}}
	for _, changes := range [][]CustomChange{
		{base, base},
		{{Path: base.Path, Name: base.Name, Before: map[string]int{"1": 1}, After: map[string]int{"1": 1}}},
	} {
		records := encodedCustomRecords(t, &CustomResults{Changes: changes})
		if _, err := readCustomRecords(records); err == nil {
			t.Errorf("accepted changes %#v", changes)
		}
	}
}

func TestCustomRecordsMixedTextRoundTrip(t *testing.T) {
	upgrade := VersionUpgrade
	original := Report{
		Complete: true,
		Changes: []Change{{
			Manager: "gomod", Check: goCheck, PackageFile: "go.mod", DepName: "example.org/lib",
			Before:     &Declaration{DepType: "require", Value: "v1.0.0"},
			After:      &Declaration{DepType: "require", Value: "v1.1.0"},
			ChangeType: ChangeModified, VersionChange: &upgrade,
		}},
		Custom: &CustomResults{Changes: []CustomChange{{Path: "tools", Name: "runtime", Before: map[string]int{"1": 1}, After: map[string]int{"2": 1}}}},
	}
	custom, err := readCustomRecords(encodedCustomRecords(t, original.Custom))
	if err != nil {
		t.Fatal(err)
	}
	replayed := original
	replayed.Custom = custom
	if got, want := replayed.Text(), original.Text(); got != want {
		t.Fatalf("text changed\n got %q\nwant %q", got, want)
	}
}

func TestCustomRecordsDistinguishNilAndEmpty(t *testing.T) {
	if _, err := readCustomRecords(nil); err == nil {
		t.Fatal("null custom records accepted")
	}
	if _, err := customRecords(nil); err == nil {
		t.Fatal("nil custom results accepted")
	}
	records, err := customRecords(&CustomResults{Changes: []CustomChange{}})
	if err != nil || records == nil || len(records) != 0 {
		t.Fatalf("empty custom results: %#v, %v", records, err)
	}
	decoded, err := readCustomRecords([]raw{})
	if err != nil || decoded == nil || decoded.Changes == nil || len(decoded.Changes) != 0 {
		t.Fatalf("empty decode: %#v, %v", decoded, err)
	}
}

func TestCustomRecordsUTF8(t *testing.T) {
	valid := CustomChange{Path: "tools", Name: "runtime", Before: map[string]int{"1": 1}, After: map[string]int{"\uFFFD": 1}}
	got, err := readCustomRecords(encodedCustomRecords(t, &CustomResults{Changes: []CustomChange{valid}}))
	if err != nil || len(got.Changes) != 1 || !maps.Equal(got.Changes[0].After, valid.After) {
		t.Fatalf("replacement character did not round-trip: %v, %v", got, err)
	}
	for _, field := range []string{"path", "name", "before", "after"} {
		bad := valid
		switch field {
		case "path":
			bad.Path = "\xff"
		case "name":
			bad.Name = "\xff"
		case "before":
			bad.Before = map[string]int{"\xff": 1}
		case "after":
			bad.After = map[string]int{"\xff": 1, "\uFFFD": 1}
		}
		if records, err := customRecords(&CustomResults{Changes: []CustomChange{valid, bad}}); err == nil || records != nil {
			t.Errorf("invalid UTF-8 in %s accepted or partial records returned", field)
		}
	}
}
