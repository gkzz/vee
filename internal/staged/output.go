package staged

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// EvidenceDestination resolves the output parent and prevents writes to the
// worktree, Git metadata directories, the index and its lock.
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
	indexInfo, err := os.Lstat(index)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	// Git can use the symlink target for both the index and its lock, even
	// when the target is missing.
	if indexInfo != nil && indexInfo.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("Git index must not be a symlink during Go evidence acquisition")
	}
	outputInfo, outputErr := os.Stat(destination)
	if outputErr != nil && !errors.Is(outputErr, os.ErrNotExist) {
		return "", outputErr
	}
	for _, protected := range []struct {
		path, label      string
		lockMayBeChanged bool
	}{
		{index, "Git index", false},
		{index + ".lock", "Git index lock", true},
	} {
		same, err := matchesGitPath(protected.path, destination, outputInfo, protected.lockMayBeChanged)
		if err != nil {
			return "", err
		}
		if same {
			return "", fmt.Errorf("Go evidence destination must not be the %s", protected.label)
		}
	}
	return destination, nil
}

func matchesGitPath(protected, destination string, outputInfo os.FileInfo, lockMayBeChanged bool) (bool, error) {
	info, err := os.Stat(protected)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if info != nil && outputInfo != nil && os.SameFile(info, outputInfo) {
		return true, nil
	}
	protectedParent, protectedName := filepath.Split(protected)
	outputName := filepath.Base(destination)
	// On case-insensitive filesystems, a lock can appear or disappear
	// between the two stats. Reserve its case variants in the same directory.
	foldNames := lockMayBeChanged || (info == nil && outputInfo == nil)
	if protectedName != outputName &&
		!(foldNames && strings.EqualFold(protectedName, outputName)) {
		return false, nil
	}
	protectedDir, err := os.Stat(protectedParent)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	outputDir, err := os.Stat(filepath.Dir(destination))
	if err != nil {
		return false, err
	}
	return os.SameFile(protectedDir, outputDir), nil
}
