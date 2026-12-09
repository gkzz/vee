package evidence

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRejectInvalidGoEvidence(t *testing.T) {
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	file := filepath.Join(t.TempDir(), "go-evidence.json")
	for _, tt := range []struct {
		name, version, manifest, source, want string
		acquiredAt                            time.Time
		duplicate                             bool
	}{
		{"identity mismatch", "v1.0.0", "module example.org/other\n", "fixture", "Go evidence module directive does not match", now, false},
		{"duplicate", "v1.0.0", "module example.org/lib\n", "fixture", "duplicate Go evidence for", now, true},
		{"invalid coordinate", "v2.0.0", "module example.org/lib\n", "fixture", "invalid module coordinate", now, false},
		{"missing source", "v1.0.0", "module example.org/lib\n", " ", "missing source", now, false},
		{"zero timestamp", "v1.0.0", "module example.org/lib\n", "fixture", "acquired_at is required", time.Time{}, false},
		{"future timestamp", "v1.0.0", "module example.org/lib\n", "fixture", "acquired_at is in the future", now.Add(time.Second), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			record := map[string]any{
				"module": "example.org/lib", "version": tt.version, "go_mod": tt.manifest,
				"source": tt.source, "acquired_at": tt.acquiredAt,
			}
			modules := []map[string]any{record}
			if tt.duplicate {
				modules = append(modules, record)
			}
			data, err := json.Marshal(map[string]any{"schema": 1, "modules": modules})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, data, 0600); err != nil {
				t.Fatal(err)
			}
			got, err := ReadGoRequirements(file, now)
			if got != nil || err == nil || !strings.HasPrefix(err.Error(), tt.want) {
				t.Fatalf("requirements = %v, error = %v, want rejection with %q", got, err, tt.want)
			}
		})
	}
}
