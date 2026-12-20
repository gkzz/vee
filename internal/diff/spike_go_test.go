package diff

import (
	"reflect"
	"testing"
)

func TestGoRuntimeSpike(t *testing.T) {
	for _, tc := range []struct {
		name    string
		raw     string
		want    map[string]string
		wantErr bool
	}{
		{"directives", "module example.org/app\ngo 1.27.0\ntoolchain go1.27.4\nrequire example.org/lib v1.0.0\n", map[string]string{"go": "1.27.0", "toolchain": "go1.27.4"}, false},
		{"explicit default", "module example.org/app\ngo 1.26\ntoolchain default\n", map[string]string{"go": "1.26", "toolchain": "default"}, false},
		{"omitted toolchain", "module example.org/app\ngo 1.26\n", map[string]string{"go": "1.26"}, false},
		{"ignore tool directive", "module example.org/app\ngo 1.27\ntool future\n", map[string]string{"go": "1.27"}, false},
		{"missing go directive", "module example.org/app\n", map[string]string{}, false},
		{"malformed", "module example.org/app\ngo [\n", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			manifest, err := declarations(tc.raw, "go.mod")
			if err == nil {
				got := goRuntime(manifest)
				if !reflect.DeepEqual(got, tc.want) {
					t.Fatalf("goRuntime() = %#v, want %#v", got, tc.want)
				}
			} else if !tc.wantErr {
				t.Fatal(err)
			}
			if (err != nil) != tc.wantErr {
				t.Fatalf("parse error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}
