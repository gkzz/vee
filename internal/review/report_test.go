package review

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestBlockingReasonsJSON(t *testing.T) {
	for _, tc := range []struct {
		name, decision string
		reasons        []BlockingReason
		want           string
	}{
		{"allow nil", "ALLOW", nil, "[]"},
		{"allow empty", "ALLOW", []BlockingReason{}, "[]"},
		{"block nil", "BLOCK", nil, ""},
		{"block empty", "BLOCK", []BlockingReason{}, ""},
		{"block populated", "BLOCK", []BlockingReason{{Code: "unsupported_scope"}}, `[{"code":"unsupported_scope"}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := Print(&out, "json", Report{Decision: tc.decision, BlockingReasons: tc.reasons}); err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(out.Bytes(), &fields); err != nil {
				t.Fatal(err)
			}
			got := fields["blocking_reasons"]
			if got != nil {
				var compact bytes.Buffer
				if err := json.Compact(&compact, got); err != nil {
					t.Fatal(err)
				}
				got = compact.Bytes()
			}
			if string(got) != tc.want {
				t.Fatalf("blocking_reasons = %q, want %q", got, tc.want)
			}
		})
	}
}
