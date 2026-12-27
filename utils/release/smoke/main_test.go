package main

import (
	"runtime"
	"runtime/debug"
	"testing"
)

func TestCheckTarget(t *testing.T) {
	for _, tc := range []struct {
		name, os, arch string
		ok             bool
	}{
		{"native", runtime.GOOS, runtime.GOARCH, true},
		{"wrong OS", "other", runtime.GOARCH, false},
		{"wrong architecture", runtime.GOOS, "other", false},
		{"missing OS", "", runtime.GOARCH, false},
		{"missing architecture", runtime.GOOS, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var settings []debug.BuildSetting
			for key, value := range map[string]string{"GOOS": tc.os, "GOARCH": tc.arch} {
				if value != "" {
					settings = append(settings, debug.BuildSetting{Key: key, Value: value})
				}
			}
			if err := checkTarget(settings); (err == nil) != tc.ok {
				t.Fatalf("checkTarget(%v) returned %v", settings, err)
			}
		})
	}
}
