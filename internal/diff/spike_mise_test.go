package diff

import (
	"reflect"
	"testing"
)

func TestMiseMinimumSpike(t *testing.T) {
	for _, tc := range []struct {
		name    string
		raw     string
		want    string
		found   bool
		wantErr bool
	}{
		{"present", "min_version = \"2026.12.1\"\n[tools]\ngo = \"1.27.0\"\n", "2026.12.1", true, false},
		{"absent", "[tools]\ngo = \"1.27.0\"\n", "", false, false},
		{"wrong type", "min_version = 2026\n", "", false, true},
		{"malformed", "min_version = [\n", "", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, found, err := miseMinimum(tc.raw)
			if (err != nil) != tc.wantErr || got != tc.want || found != tc.found {
				t.Fatalf("miseMinimum() = %q, %v, %v", got, found, err)
			}
		})
	}
}

func TestMiseLockSpike(t *testing.T) {
	raw := `[[tools.go]]
version = "1.27.0"
backend = "aqua:golang/go"

[[tools.pnpm]]
version = "10.2.0"

[[tools.go]]
version = "1.26.0"
`
	got, err := miseLock(raw)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"go": "1.26.0,1.27.0", "pnpm": "10.2.0"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("miseLock() = %#v, want %#v", got, want)
	}
}

func TestMiseLockSpikeErrors(t *testing.T) {
	for _, raw := range []string{
		"[tools]\ngo = \"1.27.0\"",
		"[[tools.go]]\nbackend = \"aqua:golang/go\"",
		"[[tools.go]]\nversion = 1",
		"[[tools.go]]\nversion = [\"1\", \"2\"]",
	} {
		if _, err := miseLock(raw); err == nil {
			t.Errorf("miseLock(%q) succeeded", raw)
		}
	}
}
