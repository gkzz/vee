package staged

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// EvidenceDestination resolves the output parent and prevents writes to the
// worktree, Git metadata directories and a separately configured index.
func (changes Changes) EvidenceDestination(destination string) (string, error) {
	parent, name := filepath.Split(destination)
	switch name {
	case "", ".", "..":
		return "", fmt.Errorf("Go evidence destination must name a file")
	}
	if parent == "" {
		parent = "."
	}
	// Resolve symlinks before cleaning ".." in an absolute path.
	parent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return "", err
	}
	parent, err = filepath.Abs(parent)
	if err != nil {
		return "", err
	}
	destination = filepath.Join(parent, name)
	for _, kind := range []string{"--show-toplevel", "--git-dir", "--git-common-dir"} {
		value, err := changes.reader.read("rev-parse", "--path-format=absolute", kind)
		if err != nil {
			return "", err
		}
		protected, err := os.Stat(strings.TrimSuffix(value, "\n"))
		if err != nil {
			return "", err
		}
		for dir := parent; ; dir = filepath.Dir(dir) {
			info, err := os.Stat(dir)
			if err != nil {
				return "", err
			}
			if os.SameFile(info, protected) {
				return "", fmt.Errorf("Go evidence destination must be outside the worktree and Git metadata")
			}
			if filepath.Dir(dir) == dir {
				break
			}
		}
	}
	index := changes.reader.index
	if index == "" {
		value, err := changes.reader.read("rev-parse", "--path-format=absolute", "--git-path", "index")
		if err != nil {
			return "", err
		}
		index = strings.TrimSuffix(value, "\n")
	}
	indexInfo, indexErr := os.Stat(index)
	outputInfo, outputErr := os.Stat(destination)
	if indexErr == nil && outputErr == nil {
		if os.SameFile(indexInfo, outputInfo) {
			return "", fmt.Errorf("Go evidence destination must not be the Git index")
		}
		return destination, nil
	}
	if (indexErr == nil && errors.Is(outputErr, os.ErrNotExist)) ||
		(outputErr == nil && errors.Is(indexErr, os.ErrNotExist)) {
		return destination, nil
	}
	// A configured index and the destination can both be absent.
	indexParent, indexName := filepath.Split(index)
	if strings.EqualFold(indexName, filepath.Base(destination)) {
		indexDir, err := os.Stat(indexParent)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		outDir, err := os.Stat(parent)
		if err != nil {
			return "", err
		}
		if indexDir != nil && os.SameFile(indexDir, outDir) {
			return "", fmt.Errorf("Go evidence destination must not be the Git index")
		}
	}
	return destination, nil
}
