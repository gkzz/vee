package osvapi

import (
	"fmt"
	"reflect"
	"testing"

	"golang.org/x/mod/module"
)

type query struct {
	path, version, token string
}

type result struct {
	ids  []string
	next string
}

type observation struct {
	state string
	ids   []string
}

// probe models ordered batch slots and pagination in memory.
func probe(targets []query, private string, send func([]query) (int, []result)) []observation {
	out := make([]observation, len(targets))
	seen := make([]map[string]bool, len(targets))
	var pending []int
	for i, target := range targets {
		if module.MatchPrefixPatterns(private, target.path) {
			out[i].state = "excluded"
			continue
		}
		out[i].state = "incomplete"
		pending = append(pending, i)
	}
	for page := 0; page < 3 && len(pending) > 0; page++ {
		var batch []query
		for _, i := range pending {
			batch = append(batch, targets[i])
		}
		status, results := send(batch)
		if status != 200 {
			for _, i := range pending {
				out[i].state = fmt.Sprintf("HTTP %d", status)
			}
			break
		}
		if len(results) != len(pending) {
			break // A missing position makes this page ambiguous.
		}
		var following []int
		for slot, i := range pending {
			r := results[slot]
			out[i].ids = append(out[i].ids, r.ids...)
			if r.next == "" {
				out[i].state = "terminal"
				continue
			}
			if seen[i][r.next] {
				continue // Keep this target incomplete and let other queries advance.
			}
			if seen[i] == nil {
				seen[i] = make(map[string]bool)
			}
			seen[i][r.next] = true
			targets[i].token = r.next
			following = append(following, i)
		}
		pending = following
	}
	return out
}

type exchange struct {
	want    []query
	status  int
	results []result
}

func replay(t *testing.T, targets []query, private string, pages []exchange) []observation {
	t.Helper()
	calls := 0
	got := probe(targets, private, func(batch []query) (int, []result) {
		if calls >= len(pages) {
			t.Fatalf("unexpected batch %v", batch)
		}
		page := pages[calls]
		calls++
		if !reflect.DeepEqual(batch, page.want) {
			t.Fatalf("batch %d: got %v, want %v", calls, batch, page.want)
		}
		return page.status, page.results
	})

	if calls != len(pages) {
		t.Fatalf("got %d calls, want %d", calls, len(pages))
	}
	return got
}

func TestBatchCoverage(t *testing.T) {
	const path = "github.com/gogo/protobuf"
	p1 := query{path, "v1.3.1", ""}
	p2 := query{path, "v1.3.2", ""}
	initial := []query{p1, p2}
	next1 := []query{{path, p1.version, "next"}}
	next2 := []query{{path, p2.version, "next"}}
	both := []query{{path, p1.version, "one"}, {path, p2.version, "two"}}
	first := result{[]string{"A"}, "next"}
	last := result{ids: []string{"B"}}
	start := exchange{initial, 200, []result{first, {}}}
	split := exchange{initial, 200, []result{{next: "one"}, {next: "two"}}}
	second := exchange{both, 200, []result{last, first}}
	empty := observation{state: "terminal"}
	b := observation{"terminal", []string{"B"}}
	ab := observation{"terminal", []string{"A", "B"}}
	unavailable := observation{state: "HTTP 503"}
	missing := observation{state: "incomplete"}

	for _, tc := range []struct {
		name          string
		pages         []exchange
		before, after observation
	}{
		{"pages", []exchange{start, {next1, 200, []result{last}}}, ab, empty},
		{"second_only", []exchange{{initial, 200, []result{{}, first}}, {next2, 200, []result{last}}}, empty, ab},
		{"repeated_token", []exchange{start, {next1, 200, []result{{next: "next"}}}}, observation{"incomplete", first.ids}, empty},
		{"shared_token", []exchange{{initial, 200, []result{first, first}}, {[]query{next1[0], next2[0]}, 200, []result{last, last}}}, ab, ab},
		{"distinct_tokens", []exchange{split, {both, 200, []result{last, {}}}}, b, empty},
		{"second_outlasts_first", []exchange{split, second, {next2, 200, []result{last}}}, b, ab},
		{"page_limit", []exchange{split, second, {next2, 200, []result{{last.ids, "more"}}}}, b, observation{"incomplete", ab.ids}},
		{"omitted", []exchange{{initial, 200, []result{{}}}}, missing, missing},
		{"partial", []exchange{start, {next1, 200, nil}}, observation{"incomplete", first.ids}, empty},
		{"initial_failure", []exchange{{initial, 503, nil}}, unavailable, unavailable},
		{"503", []exchange{start, {next1, 503, nil}}, observation{"HTTP 503", first.ids}, empty},
		{"429", []exchange{start, {next1, 429, nil}}, observation{"HTTP 429", first.ids}, empty},
	} {
		t.Run(tc.name, func(t *testing.T) {
			targets := []query{p1, p2, {"example.org/private/key", "v1.0.0", ""}}
			got := replay(t, targets, "example.org/private", tc.pages)
			want := []observation{tc.before, tc.after, {state: "excluded"}}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v, want %v", got, want)
			}
		})
	}
}
