package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/gkzz/vee/internal/custommanager"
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
	if len(settings.compiled) == 0 {
		_, err := fmt.Fprintln(out, "No custom managers configured")
		return err
	}
	root, err := os.OpenRoot(".")
	if err != nil {
		return err
	}
	defer root.Close()
	observations := make([][]previewObservation, len(settings.compiled))
	matchedPaths := make([]bool, len(settings.compiled))
	paths, err := trackedPreviewPaths()
	if err != nil {
		return err
	}
	for _, relative := range paths {
		info, err := root.Lstat(relative)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		selected := make([]int, 0, len(settings.compiled))
		for i, manager := range settings.compiled {
			if manager.Matches(relative) {
				selected = append(selected, i)
				matchedPaths[i] = true
			}
		}
		if len(selected) == 0 {
			continue
		}
		if info.Size() > 1<<20 {
			for _, i := range selected {
				observations[i] = append(observations[i], previewObservation{path: relative, oversized: true})
			}
			continue
		}
		file, err := root.Open(relative)
		if err != nil {
			return err
		}
		current, err := file.Stat()
		if err != nil || !os.SameFile(info, current) {
			file.Close()
			if err != nil {
				return err
			}
			return fmt.Errorf("%q changed while opening", relative)
		}
		content, err := io.ReadAll(io.LimitReader(file, (1<<20)+1))
		closeErr := file.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		if len(content) > 1<<20 {
			for _, i := range selected {
				observations[i] = append(observations[i], previewObservation{path: relative, oversized: true})
			}
			continue
		}
		text := string(content)
		for _, i := range selected {
			counts, extractErr := settings.compiled[i].Extract(text)
			observations[i] = append(observations[i], previewObservation{path: relative, counts: counts, incomplete: extractErr})
		}
	}
	for i, manager := range settings.compiled {
		if !matchedPaths[i] {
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
	overlaps := previewOverlaps(settings.compiled, observations)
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
	return result, nil
}

func previewOverlaps(managers []custommanager.Manager, observations [][]previewObservation) map[string][]string {
	owners := make(map[string][]string)
	for i, files := range observations {
		for _, file := range files {
			if len(file.counts) == 0 {
				continue
			}
			owners[file.path] = append(owners[file.path], managers[i].Name)
		}
	}
	overlaps := make(map[string][]string)
	for path, indexes := range owners {
		if len(indexes) > 1 {
			overlaps[path] = indexes
		}
	}
	return overlaps
}
