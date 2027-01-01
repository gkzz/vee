package report

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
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

func TestCustomTextShowsMatchLossBesideAffectedFinding(t *testing.T) {
	r := Report{
		Complete: false,
		Custom: &CustomResults{Changes: []CustomChange{
			{Path: "a/tools", Name: "runtime", Before: map[string]int{"1": 1}, After: map[string]int{"2": 1}},
			{Path: "b/tools", Name: "runtime", Before: map[string]int{"3": 2}, After: map[string]int{"4": 1}},
			{Path: "c/tools", Name: "runtime", Before: map[string]int{"5": 1}, After: map[string]int{"6": 1}},
		}},
		Diagnostics: []Diagnostic{
			{PackageFile: "b/tools", Code: "customManagerIncomplete", Message: "changed wording", Context: &DiagnosticContext{Check: customCheck, CustomName: "runtime", CustomReason: "possible match loss"}},
		},
	}
	out := r.Text()
	want := "Comparison incomplete\n\n" +
		"a/tools\n  custom manager \"runtime\" (regex)\n    before: \"1\" × 1\n    after: \"2\" × 1\n" +
		"\nb/tools\n  custom manager \"runtime\" (regex)\n    before: \"3\" × 2\n    after: \"4\" × 1\n    warning: possible match loss\n" +
		"\nc/tools\n  custom manager \"runtime\" (regex)\n    before: \"5\" × 1\n    after: \"6\" × 1\n"
	if out != want {
		t.Fatalf("text mismatch\n got %q\nwant %q", out, want)
	}
}

func TestCustomTextDoesNotShowDiagnosticDetails(t *testing.T) {
	r := Report{
		Complete:    false,
		Custom:      &CustomResults{Changes: []CustomChange{{Path: "tools", Name: "runtime", Before: map[string]int{"1": 1}, After: map[string]int{"2": 1}}}},
		Diagnostics: []Diagnostic{{PackageFile: "tools", Code: "customManagerIncomplete", Message: `custom manager "runtime": possible match loss`, Context: &DiagnosticContext{Check: customCheck, CustomName: "runtime", CustomReason: "matching source line"}}},
	}
	out := r.Text()
	if strings.Contains(out, "matching source line") || strings.Contains(out, "warning: possible match loss") {
		t.Fatalf("diagnostic details appeared in text: %s", out)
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
	for _, data := range []string{
		`[{"packageFile":"tools","name":"first","before":{"1":1},"after":{"2":1}},{"packageFile":"tools","name":"first","before":{"1":1},"after":{"2":1}}]`,
		`[{"packageFile":"tools","name":"first","before":{"1":1},"after":{"1":1}}]`,
	} {
		var records []raw
		if err := json.Unmarshal([]byte(data), &records); err != nil {
			t.Fatal(err)
		}
		if got, err := readCustomRecords(records); err == nil || got != nil {
			t.Errorf("accepted invalid records %s", data)
		}
	}
}

func TestCustomRecordsMixedTextRoundTrip(t *testing.T) {
	upgrade := VersionUpgrade
	base := Report{
		Changes: []Change{{
			Manager: "gomod", Check: goCheck, PackageFile: "go.mod", DepName: "example.org/lib",
			Before:     &Declaration{DepType: "require", Value: "v1.0.0"},
			After:      &Declaration{DepType: "require", Value: "v1.1.0"},
			ChangeType: ChangeModified, VersionChange: &upgrade,
		}},
		Custom: &CustomResults{Changes: []CustomChange{
			{Path: "tools", Name: "runtime", Before: map[string]int{"1": 1}, After: map[string]int{"2": 1}},
			{Path: "tools", Name: "runtime-alias", Before: map[string]int{"3": 2}, After: map[string]int{"4": 2}},
		}},
	}
	for _, tc := range []struct {
		name     string
		complete bool
	}{
		{name: "complete", complete: true},
		{name: "incomplete", complete: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := base
			original.Complete = tc.complete
			if !tc.complete {
				original.Diagnostics = []Diagnostic{{PackageFile: "tools", Code: "customManagerIncomplete", Message: "PRIVATE_SOURCE_LINE"}}
			}
			custom, err := readCustomRecords(encodedCustomRecords(t, original.Custom))
			if err != nil {
				t.Fatal(err)
			}
			if len(custom.Changes) != len(original.Custom.Changes) {
				t.Fatalf("got %d custom changes, want %d", len(custom.Changes), len(original.Custom.Changes))
			}
			for _, want := range original.Custom.Changes {
				if !slices.ContainsFunc(custom.Changes, func(got CustomChange) bool {
					return got.Path == want.Path && got.Name == want.Name &&
						maps.Equal(got.Before, want.Before) && maps.Equal(got.After, want.After)
				}) {
					t.Errorf("missing or changed version counts for %s in %s", want.Name, want.Path)
				}
			}
			replayed := original
			replayed.Custom = custom
			got, want := replayed.Text(), original.Text()
			if got != want {
				t.Fatalf("text changed\n got %q\nwant %q", got, want)
			}
			for _, expected := range []string{
				"example.org/lib",
				"tools\n  custom manager \"runtime\" (regex)\n    before: \"1\" × 1\n    after: \"2\" × 1",
				"tools\n  custom manager \"runtime-alias\" (regex)\n    before: \"3\" × 2\n    after: \"4\" × 2",
			} {
				if !strings.Contains(got, expected) {
					t.Errorf("mixed output missing %q: %s", expected, got)
				}
			}
			if tc.complete {
				if !strings.Contains(got, "1 changed requirement, 2 custom manager results") {
					t.Errorf("mixed totals not kept separate: %s", got)
				}
				return
			}
			if !strings.Contains(got, "Comparison incomplete") || strings.Contains(got, "changed requirement") ||
				strings.Contains(got, "custom manager result") || strings.Contains(got, "No dependency changes") ||
				strings.Contains(got, "PRIVATE_SOURCE_LINE") {
				t.Errorf("incomplete output lost findings, included totals, or leaked diagnostics: %s", got)
			}
		})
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

func TestCustomRecordValidationParity(t *testing.T) {
	for _, tc := range []struct {
		path, name string
		counts     map[string]int
		valid      bool
	}{
		{"tools", "runtime", map[string]int{"1": 9999, "2": 1}, true},
		{"dir/�", "�", map[string]int{"�": 1}, true},
		{"tools", "", map[string]int{"1": 1}, false},
		{"", "runtime", map[string]int{"1": 1}, false},
		{".", "runtime", map[string]int{"1": 1}, false},
		{"/tools", "runtime", map[string]int{"1": 1}, false},
		{"../tools", "runtime", map[string]int{"1": 1}, false},
		{"dir//tools", "runtime", map[string]int{"1": 1}, false},
		{"dir\\tools", "runtime", map[string]int{"1": 1}, false},
		{"dir\x00tools", "runtime", map[string]int{"1": 1}, false},
		{"tools", "runtime", map[string]int{"": 1}, false},
		{"tools", "runtime", map[string]int{"1": -1}, false},
		{"tools", "runtime", map[string]int{"1": 0}, false},
		{"tools", "runtime", map[string]int{"1": 10001}, false},
		{"tools", "runtime", map[string]int{"1": 10000, "2": 1}, false},
	} {
		for _, change := range []CustomChange{
			{Path: tc.path, Name: tc.name, Before: tc.counts},
			{Path: tc.path, Name: tc.name, After: tc.counts},
		} {
			item, err := customRecord(change)
			if (err == nil) != tc.valid || (!tc.valid && item != nil) {
				t.Errorf("writer accepted=%v for %+v", err == nil, change)
			}
			// Exercise the reader even when the writer rejects the input.
			data, err := json.Marshal(record{"packageFile": tc.path, "name": tc.name, "before": nonNilCounts(change.Before), "after": nonNilCounts(change.After)})
			if err != nil {
				t.Fatal(err)
			}
			got, err := readCustomRecord(data)
			if (err == nil) != tc.valid {
				t.Errorf("reader accepted=%v for %s", err == nil, data)
			}
			if tc.valid && (got.Before == nil || got.After == nil || !maps.Equal(change.Before, got.Before) || !maps.Equal(change.After, got.After)) {
				t.Errorf("counts lost: %+v", got)
			}
		}
	}
}

func TestCustomCollectionsRejectInvalidChangesAtomically(t *testing.T) {
	first := CustomChange{Path: "tools", Name: "first", Before: map[string]int{"1": 1}}
	for _, second := range []CustomChange{
		{Path: "tools", Name: "first", After: map[string]int{"2": 1}},
		{Path: "tools", Name: "second"},
		{Path: "tools", Name: "second", Before: map[string]int{"1": 1}, After: map[string]int{"1": 1}},
		{Path: "tools", Name: "second", Before: map[string]int{"1": -1}},
	} {
		if records, err := customRecords(&CustomResults{Changes: []CustomChange{first, second}}); err == nil || records != nil {
			t.Errorf("writer accepted or returned partial records for %+v", second)
		}
	}
	for _, bad := range []raw{
		raw(`{"packageFile":"tools","name":"second","before":{},"after":{"1":0}}`),
		raw("{\"packageFile\":\"tools\",\"name\":\"\xff\",\"before\":{},\"after\":{\"1\":1}}"),
	} {
		if result, err := readCustomRecords([]raw{raw(`{"packageFile":"tools","name":"first","before":{"1":1},"after":{}}`), bad}); err == nil || result != nil {
			t.Error("reader accepted or returned partial records")
		}
	}
}

func TestCustomRecordStrictJSON(t *testing.T) {
	for i, data := range []string{
		`{"packageFile":"tools","name":"runtime","before":{"1":10001,"1":1},"after":{"2":1}}`,
		`{"packageFile":"tools","name":"runtime","name":"other","before":{},"after":{"2":1}}`,
		`{"packageFile":"tools","name":"runtime","n\u0061me":"other","before":{},"after":{"2":1}}`,
		`{"packageFile":"tools","name":"runtime","before":{},"after":{"2":1,"\u0032":2}}`,
		`{"packageFile":"tools","name":"runtime","before":{"\ud800":1},"after":{"2":1}}`,
		`{"packageFile":"tools","name":"runtime","before":{},"after":{"\udfff":1}}`,
		`{"packageFile":"tools","name":"runtime","before":{},"after":{"\uD800":1,"�":2}}`,
		`{"packageFile":"tools","name":"runtime","before":{},"after":{"2":1},"PRIVATE_PATTERN":true}`,
		`{"packageFile":"tools","name":"runtime","before":{},"after":{"2":1},"pattern":"PRIVATE_PATTERN"}`,
		`{"packageFile":"tools","name":"runtime","before":{},"after":{"2":1},"source":"PRIVATE_SOURCE_LINE"}`,
		`{"packageFile":"tools","name":"runtime","before":{},"after":{"2":1}} null`,
	} {
		if _, err := readCustomRecord(raw(data)); err == nil || strings.Contains(err.Error(), "PRIVATE_PATTERN") || strings.Contains(err.Error(), "PRIVATE_SOURCE_LINE") {
			t.Errorf("invalid record accepted or diagnostic disclosed data in case %d", i)
		}
		if got, err := readCustomRecords([]raw{raw(data)}); err == nil || got != nil || strings.Contains(err.Error(), "PRIVATE_PATTERN") || strings.Contains(err.Error(), "PRIVATE_SOURCE_LINE") {
			t.Errorf("invalid collection accepted or diagnostic disclosed data in case %d", i)
		}
	}
	data := raw(`{"packageFile":"tools","name":"runtime","before":{"\ud83d\ude80":1},"after":{"�":2}}`)
	if got, err := readCustomRecord(data); err != nil || got.Before["🚀"] != 1 || got.After["�"] != 2 {
		t.Fatalf("valid Unicode lost: %+v, %v", got, err)
	}
}

func TestCustomRecordRequiresChangedDistribution(t *testing.T) {
	for _, tc := range []struct {
		name          string
		before, after map[string]int
		changed       bool
	}{
		{"same counts", map[string]int{"1": 2}, map[string]int{"1": 2}, false},
		{"both empty", nil, map[string]int{}, false},
		{"count changed", map[string]int{"1": 2}, map[string]int{"1": 1}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			change := CustomChange{Path: "tools", Name: "runtime", Before: tc.before, After: tc.after}
			if item, err := customRecord(change); (err == nil) != tc.changed || (item != nil) != tc.changed {
				t.Errorf("writer returned %v, %v", item, err)
			}
			// Construct the input independently of the writer's validation.
			data, err := json.Marshal(record{
				"packageFile": change.Path, "name": change.Name,
				"before": nonNilCounts(tc.before), "after": nonNilCounts(tc.after),
			})
			if err != nil {
				t.Fatal(err)
			}
			if got, err := readCustomRecord(data); (err == nil) != tc.changed {
				t.Errorf("reader returned %+v, %v", got, err)
			}
		})
	}
}

func TestCustomWarningOnlyOnAffectedManager(t *testing.T) {
	r := Report{SchemaVersion: 6, Replay: &ReplayScope{Enabled: []string{goCheck, npmCheck, toolsCheck, customCheck}, CustomNames: []string{"first", "second"}},
		Custom: &CustomResults{Changes: []CustomChange{
			{Path: "tools", Name: "first", Before: map[string]int{"1": 2}, After: map[string]int{"2": 1}},
			{Path: "tools", Name: "second", Before: map[string]int{"1": 1}, After: map[string]int{"2": 1}},
		}},
		Diagnostics: []Diagnostic{{PackageFile: "tools", Code: "customManagerIncomplete", Context: &DiagnosticContext{Check: customCheck, CustomName: "first", CustomReason: "possible match loss"}}}}
	data, err := r.JSONV6()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := ReadV6([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{r.Text(), saved.Text()} {
		first, second, found := strings.Cut(text, `custom manager "second"`)
		if !found || strings.Count(first, "warning: possible match loss") != 1 || strings.Contains(second, "warning:") {
			t.Error("warning attributed to wrong manager")
		}
	}
}
