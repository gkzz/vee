package report

import (
	"fmt"
	"strings"
	"testing"
)

func TestCustomV6RoundTrip(t *testing.T) {
	r := Report{SchemaVersion: 6, Complete: true, Replay: &ReplayScope{Enabled: []string{goCheck, npmCheck, toolsCheck, "custom.regex"}, CustomNames: []string{"a", "b"}}, Custom: &CustomResults{Changes: []CustomChange{{Path: "tools", Name: "a", Before: map[string]int{"v": 2}, After: map[string]int{"v": 1}}}}}
	data, err := r.JSONV6()
	if err != nil {
		t.Fatal(err)
	}
	if saved, err := ReadV6([]byte(data)); err != nil || saved.Text() != r.Text() {
		t.Fatalf("round trip: %v", err)
	}
	for _, invalid := range []string{
		strings.Replace(data, `["a","b"]`, `["b","a"]`, 1),
		strings.Replace(data, `["a","b"]`, `["a","a"]`, 1),
		strings.Replace(data, `["a","b"]`, `[]`, 1),
		strings.Replace(data, `"name":"a"`, `"name":"x"`, 1),
		strings.Replace(data, `"v":2`, `"v":10001`, 1),
	} {
		if _, err := ReadV6([]byte(invalid)); err == nil {
			t.Error("accepted invalid custom report")
		}
	}
	if out, err := r.jsonV6(len(data) - 1); err == nil || out != "" {
		t.Fatal("partial oversized output")
	}
}

func TestCustomDiagnosticPairs(t *testing.T) {
	d := Diagnostic{PackageFile: "tools", Code: "customManagerIncomplete", Context: &DiagnosticContext{Check: customCheck, CustomName: "a", CustomReason: "possible match loss"}}
	c := CustomChange{Path: "tools", Name: "a", Before: map[string]int{"v": 2}, After: map[string]int{"v": 1}}
	r := Report{SchemaVersion: 6, Replay: &ReplayScope{Enabled: []string{goCheck, npmCheck, toolsCheck, customCheck}, CustomNames: []string{"a", "b"}}, Custom: &CustomResults{Changes: []CustomChange{c}}, Diagnostics: []Diagnostic{d}}
	check := func(want bool) {
		t.Helper()
		data, err := r.JSONV6()
		if (err == nil) != want || !want && data != "" {
			t.Fatalf("valid=%t: %v", want, err)
		}
		if want && strings.Contains(data, "PRIVATE") {
			t.Error("diagnostic leaked")
		}
	}
	d.Message = "PRIVATE"
	r.Diagnostics[0] = d
	check(true)
	r.Diagnostics = append(r.Diagnostics, d)
	check(false)
	r.Diagnostics = r.Diagnostics[:1]
	r.Custom.Changes = nil
	check(false)
	r.Custom.Changes = []CustomChange{c}
	c.After["v"] = 3
	check(false)
	d.Context.CustomReason = "input limit exceeded"
	check(false)
	d.Context.CustomName = "b"
	check(true)
	d.Context.CustomName = "unknown"
	check(false)
	d.Context.CustomName = "b"
	d.Context.CustomReason = "PRIVATE"
	check(false)
}

func TestCustomNameBudget(t *testing.T) {
	names := make([]string, customSettingsBytes/32+1)
	for i := range names {
		names[i] = fmt.Sprintf("tool-%05d", i)
	}
	for _, tc := range []struct {
		names []string
		valid bool
	}{
		{names, false}, {names[:len(names)-1], true},
		{[]string{strings.Repeat("x", customSettingsBytes)}, true},
		{[]string{strings.Repeat("x", customSettingsBytes), "y"}, false},
	} {
		if (validateCustomNames(tc.names) == nil) != tc.valid {
			t.Errorf("unexpected limit for %d names", len(tc.names))
		}
	}
}
