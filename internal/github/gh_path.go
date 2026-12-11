package github

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// findGH follows PATH order without letting the working directory or a
// reviewed worktree select gh. Its filtered PATH also applies to gh helpers.
func findGH(worktree string) (string, string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", "", ErrGHExecutable
	}
	cwdInfo, err := os.Stat(cwd)
	if err != nil {
		return "", "", ErrGHExecutable
	}
	var worktreeInfo os.FileInfo
	if worktree != "" {
		if !filepath.IsAbs(worktree) {
			return "", "", ErrGHExecutable
		}
		worktreeInfo, err = os.Stat(worktree)
		if err != nil || !worktreeInfo.IsDir() {
			return "", "", ErrGHExecutable
		}
	}

	var executable string
	var dirs []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		dir, info, ok := resolveGHPath(dir, worktreeInfo)
		if !ok || !info.IsDir() || os.SameFile(cwdInfo, info) || strings.ContainsRune(dir, os.PathListSeparator) {
			continue
		}
		dirs = append(dirs, dir)
		if executable != "" {
			continue
		}
		candidate, err := exec.LookPath(filepath.Join(dir, "gh"))
		if err != nil {
			continue
		}
		candidate, info, ok = resolveGHPath(candidate, worktreeInfo)
		if !ok || !info.Mode().IsRegular() {
			continue
		}
		parent, err := os.Stat(filepath.Dir(candidate))
		if err == nil && !os.SameFile(cwdInfo, parent) {
			executable = candidate
		}
	}
	if executable == "" {
		return "", "", ErrGHExecutable
	}
	return executable, strings.Join(dirs, string(os.PathListSeparator)), nil
}

// Resolve each component before advancing so a link in the worktree cannot
// choose the executable, even when the final destination is outside it.
func resolveGHPath(path string, worktree os.FileInfo) (string, os.FileInfo, bool) {
	if !filepath.IsAbs(path) {
		return "", nil, false
	}
	separator := string(filepath.Separator)
	remaining := filepath.FromSlash(path)
	var resolved string
	var info os.FileInfo
	links := 0
	for {
		if filepath.IsAbs(remaining) {
			volume := filepath.VolumeName(remaining)
			resolved = volume + separator
			remaining = strings.TrimLeft(remaining[len(volume):], separator)
			var err error
			info, err = os.Lstat(resolved)
			if err != nil {
				return "", nil, false
			}
		}
		if worktree != nil && os.SameFile(worktree, info) {
			return "", nil, false
		}
		if remaining == "" {
			return resolved, info, true
		}
		if !info.IsDir() {
			return "", nil, false
		}

		part, rest, _ := strings.Cut(remaining, separator)
		remaining = strings.TrimLeft(rest, separator)
		next := filepath.Join(resolved, part)
		nextInfo, err := os.Lstat(next)
		if err != nil {
			return "", nil, false
		}
		// Windows can report directory junctions as irregular files.
		if nextInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 {
			resolved, info = next, nextInfo
			continue
		}
		links++
		if links > 255 {
			return "", nil, false
		}
		target, err := os.Readlink(next)
		if err != nil {
			return "", nil, false
		}
		target = filepath.FromSlash(target)
		if !filepath.IsAbs(target) && (filepath.VolumeName(target) != "" || strings.HasPrefix(target, separator)) {
			return "", nil, false
		}
		remaining = target + separator + remaining
	}
}
