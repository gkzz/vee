package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/gkzz/vee/internal/compare"
	"github.com/gkzz/vee/internal/custommanager"
	"github.com/gkzz/vee/internal/diff"
)

type previewObservation struct {
	path       string
	counts     map[string]int
	oversized  bool
	incomplete error
}

func previewLocalSettings(out io.Writer) error {
	settings, err := readLocalSettings()
	if err != nil {
		return fmt.Errorf(".veerc.json: %w", err)
	}
	options := settings.resolve(diff.Options{})
	managers := options.CustomManagers
	slices.SortFunc(managers, func(a, b custommanager.Manager) int { return strings.Compare(a.Name, b.Name) })
	var paths []string
	var root *os.Root
	if len(managers) != 0 {
		root, err = os.OpenRoot(".")
		if err != nil {
			return err
		}
		defer root.Close()
		paths, err = trackedPreviewPaths()
		if err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintln(out, "Built-in checks:", strings.Join(compare.BuiltInChecks(options), ", ")); err != nil {
		return err
	}
	if len(managers) == 0 {
		_, err := fmt.Fprintln(out, "No custom managers configured")
		return err
	}
	observations := make([][]previewObservation, len(managers))
	overlaps := make(map[string][]string)
	for _, relative := range paths {
		selected := make([]int, 0, len(managers))
		for i, manager := range managers {
			if manager.Matches(relative) {
				selected = append(selected, i)
			}
		}
		if len(selected) == 0 {
			continue
		}
		content, err := readPreviewFile(root, relative)
		if err != nil {
			if err == errPreviewDeleted {
				continue
			}
			// Never include OS errors, local paths or file contents in a gap.
			if err != errPreviewNonRegular && err != errPreviewTooLarge {
				err = errPreviewUnreadable
			}
			for _, i := range selected {
				observations[i] = append(observations[i], previewObservation{
					path: relative, oversized: err == errPreviewTooLarge, incomplete: err,
				})
			}
			continue
		}
		text := string(content)
		// Compare the captured bytes, even when patterns include different context.
		first := make(map[[2]int]int)
		shared := make(map[int]bool)
		for _, i := range selected {
			var visit func(int, int)
			if len(selected) > 1 {
				visit = func(start, end int) {
					span := [2]int{start, end}
					if owner, ok := first[span]; ok {
						shared[owner], shared[i] = true, true
					} else {
						first[span] = i
					}
				}
			}
			counts, extractErr := managers[i].ExtractWithPositions(text, visit)
			observations[i] = append(observations[i], previewObservation{path: relative, counts: counts, incomplete: extractErr})
		}
		for i := range shared {
			overlaps[relative] = append(overlaps[relative], managers[i].Name)
		}
	}
	for i, manager := range managers {
		if len(observations[i]) == 0 {
			if _, err := fmt.Fprintf(out, "Unmatched rule %q\n", manager.Name); err != nil {
				return err
			}
			continue
		}
		for _, observation := range observations[i] {
			if observation.oversized {
				if _, err := fmt.Fprintf(out, "%q %q: input exceeds 1 MiB\n", manager.Name, observation.path); err != nil {
					return err
				}
				continue
			}
			if len(observation.counts) == 0 && observation.incomplete != nil {
				if _, err := fmt.Fprintf(out, "%q %q: coverage incomplete (%s)\n", manager.Name, observation.path, observation.incomplete); err != nil {
					return err
				}
				continue
			}
			versions := make([]string, 0, len(observation.counts))
			for version := range observation.counts {
				versions = append(versions, version)
			}
			sort.Strings(versions)
			if len(versions) == 0 {
				if _, err := fmt.Fprintf(out, "%q %q: no matches\n", manager.Name, observation.path); err != nil {
					return err
				}
				continue
			}
			for _, version := range versions {
				if _, err := fmt.Fprintf(out, "%q %q: %q × %d\n", manager.Name, observation.path, version, observation.counts[version]); err != nil {
					return err
				}
			}
			if observation.incomplete != nil {
				if _, err := fmt.Fprintf(out, "%q %q: coverage incomplete (%s)\n", manager.Name, observation.path, observation.incomplete); err != nil {
					return err
				}
			}
		}
	}
	paths = paths[:0]
	for path := range overlaps {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		owners := overlaps[path]
		sort.Strings(owners)
		quotedOwners := make([]string, len(owners))
		for i, owner := range owners {
			quotedOwners[i] = strconv.Quote(owner)
		}
		if _, err := fmt.Fprintf(out, "Possible overlap in %q: %s\n", path, strings.Join(quotedOwners, ", ")); err != nil {
			return err
		}
	}
	return nil
}

func trackedPreviewPaths() ([]string, error) {
	command := exec.Command("git", "ls-files", "-z")
	raw, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("list tracked files: %w", err)
	}
	paths := bytes.Split(raw, []byte{0})
	result := make([]string, 0, len(paths))
	for _, path := range paths {
		if len(path) == 0 {
			continue
		}
		result = append(result, filepath.ToSlash(string(path)))
	}
	sort.Strings(result)
	return slices.Compact(result), nil
}

var (
	errPreviewNonRegular = errors.New("not a regular file")
	errPreviewTooLarge   = errors.New("input exceeds 1 MiB")
	errPreviewDeleted    = errors.New("deleted working tree file")
	errPreviewUnreadable = errors.New("cannot read file")
)

// Pin each verified directory. Resolving the whole path again after checking
// its ancestors would allow a replacement symlink to redirect the read.
func readPreviewFile(root *os.Root, relative string) ([]byte, error) {
	dir := root
	defer func() {
		if dir != root {
			dir.Close()
		}
	}()
	for {
		name, rest, more := strings.Cut(relative, "/")
		info, err := dir.Lstat(name)
		if os.IsNotExist(err) {
			return nil, errPreviewDeleted
		}
		if err != nil {
			return nil, err
		}
		if !more {
			return readPreviewLeaf(dir, name, info)
		}
		if !info.IsDir() {
			return nil, errPreviewNonRegular
		}
		child, err := dir.OpenRoot(name)
		if err != nil {
			return nil, err
		}
		if dir != root {
			dir.Close()
		}
		dir = child
		current, err := dir.Stat(".")
		if err != nil || !os.SameFile(info, current) {
			return nil, errPreviewUnreadable
		}
		relative = rest
	}
}

func readPreviewLeaf(dir *os.Root, name string, info os.FileInfo) ([]byte, error) {
	const limit = 1 << 20
	if !info.Mode().IsRegular() {
		return nil, errPreviewNonRegular
	}
	if info.Size() > limit {
		return nil, errPreviewTooLarge
	}
	file, err := dir.Open(name)
	if err != nil {
		return nil, err
	}
	current, err := file.Stat()
	if err != nil || !os.SameFile(info, current) {
		file.Close()
		return nil, errPreviewUnreadable
	}
	content, readErr := io.ReadAll(io.LimitReader(file, limit+1))
	closeErr := file.Close()
	if readErr != nil || closeErr != nil {
		return nil, errPreviewUnreadable
	}
	if len(content) > limit {
		return nil, errPreviewTooLarge
	}
	return content, nil
}
