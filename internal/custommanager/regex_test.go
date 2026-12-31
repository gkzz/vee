package custommanager

import (
	"maps"
	"strings"
	"testing"
)

func TestCountVersions(t *testing.T) {
	for _, tc := range []struct {
		pattern, data string
		want          map[string]int
		gap           error
	}{
		{`v(?P<version>\d+)`, "v2 v1 v2", map[string]int{"1": 1, "2": 2}, nil},
		{`(x)(?P<version>\d+)(y)`, "x3y", map[string]int{"3": 1}, nil},
		{`v(?P<version>\d*)`, "v1 v", map[string]int{"1": 1}, ErrCapture},
		{`v(?P<version>\d+)?`, "v", nil, ErrCapture},
		{`(?P<version>\d*)`, "", nil, ErrCapture},
		{`v(?P<version>\d*)`, strings.Repeat("v", 10001), nil, ErrMatchLimit},
		{`(?P<version>v)`, strings.Repeat("v", 10000), map[string]int{"v": 10000}, nil},
	} {
		managers, err := Compile([]Rule{{"test", Regex, ".*", tc.pattern}})
		if err != nil {
			t.Fatal(err)
		}
		counts, gap := managers[0].Extract(tc.data)
		if !maps.Equal(counts, tc.want) || gap != tc.gap {
			t.Errorf("%s (%d bytes): got %v, %v", tc.pattern, len(tc.data), counts, gap)
		}
	}
}

func TestExtractWithPositions(t *testing.T) {
	managers, err := Compile([]Rule{{"tool", Regex, ".*", `v(?P<version>[0-9]+)?`}})
	if err != nil {
		t.Fatal(err)
	}
	var spans [][2]int
	visit := func(start, end int) { spans = append(spans, [2]int{start, end}) }
	counts, err := managers[0].ExtractWithPositions("αv7 v v7", visit)
	if err != ErrCapture || !maps.Equal(counts, map[string]int{"7": 2}) || len(spans) != 2 || spans[0] != [2]int{3, 4} || spans[1] != [2]int{8, 9} {
		t.Fatalf("counts %v, positions %v, error %v", counts, spans, err)
	}
	spans = nil
	counts, err = managers[0].ExtractWithPositions(strings.Repeat("v7 ", 10001), visit)
	if err != ErrMatchLimit || counts != nil || len(spans) != 0 {
		t.Fatalf("overflow yielded %d positions, counts %v, error %v", len(spans), counts, err)
	}
}
