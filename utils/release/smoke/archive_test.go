package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestVerifiedBinary(t *testing.T) {
	for _, archive := range []struct {
		name       string
		mode       int64
		executable bool
	}{
		{"vee.tar.gz", 0755, true},
		{"no-execute.tar.gz", 0644, false},
		{"group-only.tar.gz", 0654, false},
		{"vee.zip", 0, true},
	} {
		name := archive.name
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			var buf bytes.Buffer
			payload := []byte("test binary")
			if filepath.Ext(name) == ".zip" {
				w := zip.NewWriter(&buf)
				f, err := w.Create("vee.exe")
				if err != nil {
					t.Fatal(err)
				}
				if _, err = f.Write(payload); err != nil {
					t.Fatal(err)
				}
				if err = w.Close(); err != nil {
					t.Fatal(err)
				}
			} else {
				gz := gzip.NewWriter(&buf)
				w := tar.NewWriter(gz)
				if err := w.WriteHeader(&tar.Header{Name: "vee", Size: int64(len(payload)), Mode: archive.mode}); err != nil {
					t.Fatal(err)
				}
				if _, err := w.Write(payload); err != nil {
					t.Fatal(err)
				}
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
				if err := gz.Close(); err != nil {
					t.Fatal(err)
				}
			}
			path := filepath.Join(dir, name)
			if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			row := fmt.Sprintf("%x  %s\n", sha256.Sum256(buf.Bytes()), name)
			for _, tc := range []struct {
				name, manifest string
				ok             bool
			}{
				{"valid-checksum", row, archive.executable},
				{"missing", "", false},
				{"duplicate", row + row, false},
				{"wrong", fmt.Sprintf("%064d  %s\n", 0, name), false},
			} {
				t.Run(tc.name, func(t *testing.T) {
					if err := os.WriteFile(filepath.Join(dir, "checksums.txt"), []byte(tc.manifest), 0600); err != nil {
						t.Fatal(err)
					}
					got, digest, err := verifiedBinary(path)
					if tc.ok && digest != fmt.Sprintf("%x", sha256.Sum256(buf.Bytes())) {
						t.Fatalf("wrong archive digest %q", digest)
					}
					if tc.ok && (err != nil || !bytes.Equal(got, payload)) {
						t.Fatalf("binary=%q err=%v", got, err)
					}
					if !tc.ok && err == nil {
						t.Fatal("accepted invalid archive or checksum")
					}
				})
			}
		})
	}
}
