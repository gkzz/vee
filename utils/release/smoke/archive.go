package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Verify and extract from the same bytes. Never use archive paths as output paths.
func verifiedBinary(path string) ([]byte, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	sums, err := os.ReadFile(filepath.Join(filepath.Dir(path), "checksums.txt"))
	if err != nil {
		return nil, "", err
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	var matches int
	for line := range strings.Lines(string(sums)) {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == filepath.Base(path) {
			matches++
			if fields[0] != digest {
				return nil, "", fmt.Errorf("SHA-256 mismatch for %s", path)
			}
		}
	}
	if matches != 1 {
		return nil, "", fmt.Errorf("expected one checksum for %s, got %d", path, matches)
	}
	binary, err := extractBinary(path, data)
	return binary, digest, err
}

func extractBinary(path string, data []byte) ([]byte, error) {
	if filepath.Ext(path) == ".zip" {
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, err
		}
		var entry *zip.File
		for _, f := range z.File {
			if f.Name == "vee.exe" {
				if entry != nil || !f.Mode().IsRegular() {
					return nil, fmt.Errorf("invalid vee.exe entry")
				}
				entry = f
			}
		}
		if entry == nil {
			return nil, fmt.Errorf("missing vee.exe")
		}
		f, err := entry.Open()
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return io.ReadAll(f)
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var binary []byte
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if h.Name == "vee" {
			if binary != nil || h.Typeflag != tar.TypeReg {
				return nil, fmt.Errorf("invalid vee entry")
			}
			if h.Mode&0100 == 0 {
				return nil, fmt.Errorf("vee entry lacks owner execute permission")
			}
			binary, err = io.ReadAll(tr)
			if err != nil {
				return nil, err
			}
		}
	}
	if binary == nil {
		return nil, fmt.Errorf("missing vee")
	}
	return binary, nil
}
