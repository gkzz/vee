package osvapi

import "testing"

// One staged upgrade, synthetic advisory IDs, and two preauthorized public targets.
func TestReviewDemo(t *testing.T) {
	const path = "example.org/demo"
	ids := func(values ...string) result { return result{ids: values} }
	finding := ids("A")
	before := query{path, "v1.0.0", ""}
	after := query{path, "v1.1.0", ""}
	initial := []query{before, after}
	before2 := query{path, before.version, "before2"}
	after2 := query{path, after.version, "after2"}

	for _, tc := range []struct {
		name      string
		pages     []exchange
		wantLabel string
		wantCode  int
	}{
		{"empty", []exchange{{initial, 200, []result{{}, {}}}}, "ALLOW: no findings", 0},
		{"still_reported", []exchange{{initial, 200, []result{finding, finding}}}, "ALLOW: still reported", 0},
		{"added", []exchange{{initial, 200, []result{finding, ids("A", "B")}}}, "BLOCK: newly reported", 4},
		{"replaced", []exchange{{initial, 200, []result{finding, ids("B")}}}, "BLOCK: newly reported", 4},
		{"subset", []exchange{{initial, 200, []result{ids("A", "B"), finding}}}, "ALLOW: still reported", 0},
		{"overlap", []exchange{{initial, 200, []result{ids("A", "B"), ids("B", "C")}}}, "BLOCK: newly reported", 4},
		{"duplicate", []exchange{{initial, 200, []result{finding, ids("A", "A")}}}, "ALLOW: still reported", 0},
		{"repeated_token", []exchange{
			{initial, 200, []result{{}, {ids: finding.ids, next: "after2"}}},
			{[]query{after2}, 200, []result{{next: "after2"}}},
		}, "BLOCK: unknown", 3},
		{"no_longer_reported", []exchange{{initial, 200, []result{finding, {}}}}, "ALLOW: no longer reported", 0},
		{"new_on_page_two", []exchange{
			{initial, 200, []result{{}, {next: "after2"}}},
			{[]query{after2}, 200, []result{finding}},
		}, "BLOCK: newly reported", 4},
		{"before_page_two", []exchange{
			{initial, 200, []result{{next: "before2"}, {}}},
			{[]query{before2}, 200, []result{finding}},
		}, "ALLOW: no longer reported", 0},
		{"both_page_two", []exchange{
			{initial, 200, []result{{next: "before2"}, {next: "after2"}}},
			{[]query{before2, after2}, 200, []result{finding, finding}},
		}, "ALLOW: still reported", 0},
		{"missing_slot", []exchange{{initial, 200, []result{finding}}}, "BLOCK: unknown", 3},
		{"partial", []exchange{
			{initial, 200, []result{{}, {ids: finding.ids, next: "after2"}}},
			{[]query{after2}, 429, nil},
		}, "BLOCK: unknown", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := replay(t, []query{before, after}, "", tc.pages)
			label, code := decide(got[0], got[1])
			t.Logf("Before %s %v → After %s %v | %s (exit %d)", got[0].state, got[0].ids, got[1].state, got[1].ids, label, code)
			if label != tc.wantLabel || code != tc.wantCode {
				t.Errorf("got %q (exit %d), want %q (exit %d)", label, code, tc.wantLabel, tc.wantCode)
			}
		})
	}
}

func decide(before, after observation) (string, int) {
	if before.state != "terminal" || after.state != "terminal" {
		return "BLOCK: unknown", 3
	}
	known := make(map[string]bool, len(before.ids))
	for _, id := range before.ids {
		known[id] = true
	}
	for _, id := range after.ids {
		if !known[id] {
			return "BLOCK: newly reported", 4
		}
	}
	switch {
	case len(after.ids) > 0:
		return "ALLOW: still reported", 0
	case len(before.ids) > 0:
		return "ALLOW: no longer reported", 0
	default:
		return "ALLOW: no findings", 0
	}
}
